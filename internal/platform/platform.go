// Package platform wires ingest, workers and the scheduler into one
// event pipeline: an event happens, a handler runs, the outcome is logged.
package platform

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Eganathan/NoCodeRest-lite/internal/auth"
	"github.com/Eganathan/NoCodeRest-lite/internal/config"
	"github.com/Eganathan/NoCodeRest-lite/internal/store"
)

// Documented bounds (REST spec R-38). Going over one names the bound (R-39).
const (
	MaxPayloadBytes = 256 << 10
	DefaultPageSize = 20
	MaxPageSize     = 50
	RatePerMinute   = 600
)

type Platform struct {
	Cfg      config.Config
	Store    *store.Store
	Resolver auth.Resolver
	Log      *slog.Logger
	Client   *http.Client // for http_callback handlers

	wake   chan struct{}
	limits sync.Map // credential name -> *rateWindow
}

type rateWindow struct {
	mu    sync.Mutex
	start time.Time
	count int
}

func New(cfg config.Config, st *store.Store) *Platform {
	p := &Platform{Cfg: cfg, Store: st, Log: slog.Default(),
		Client: &http.Client{Timeout: 10 * time.Second}, wake: make(chan struct{}, 1)}
	p.Resolver = auth.Resolver{Store: st, Identities: cfg.Identities}
	if cfg.FirebaseProject != "" {
		p.Resolver.Verifier = &auth.FirebaseVerifier{ProjectID: cfg.FirebaseProject}
	}
	return p
}

func (p *Platform) Wake() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Run starts workers and the scheduler; blocks until ctx is cancelled.
// Idle until something arrives: workers park on the wake channel, the
// scheduler parks on a timer (never polling).
func (p *Platform) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for i := 0; i < p.Cfg.Workers; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); p.worker(ctx) }()
	}
	wg.Add(1)
	go func() { defer wg.Done(); p.scheduler(ctx) }()
	p.Wake() // drain anything left from before a restart
	<-ctx.Done()
	wg.Wait()
}

func (p *Platform) worker(ctx context.Context) {
	for {
		ev, ok, err := p.Store.ClaimNext()
		if err != nil {
			p.Log.Error("claim", "err", err)
		}
		if ok {
			p.handle(ctx, ev)
			continue
		}
		// Nothing due: park until woken or a retry becomes due.
		select {
		case <-ctx.Done():
			return
		case <-p.wake:
		case <-time.After(30 * time.Second):
		}
	}
}

func (p *Platform) handle(ctx context.Context, ev store.Event) {
	handler, callback := "log", ""
	if ep, ok := p.Cfg.Endpoint(ev.Source); ok && ev.Type == "webhook" {
		handler, callback = ep.Handler, ep.CallbackURL
	}
	if job, ok := p.Cfg.Job(ev.Source); ok && ev.Type != "webhook" {
		handler, callback = job.Handler, job.CallbackURL
	}
	var err error
	switch handler {
	case "http_callback":
		err = p.callback(ctx, callback, ev)
	default: // log: record only; payload never written to logs (R-42)
		p.Log.Info("event", "id", ev.ID, "project", ev.Project, "type", ev.Type, "source", ev.Source)
	}
	if err == nil {
		_ = p.Store.Complete(ev.ID)
		return
	}
	dead, ferr := p.Store.Fail(ev.ID, ev.Attempts, p.Cfg.MaxAttempts, err.Error())
	if ferr != nil {
		p.Log.Error("fail-record", "id", ev.ID, "err", ferr)
	}
	if dead {
		p.Log.Warn("event dead-lettered", "id", ev.ID, "source", ev.Source)
	} else {
		time.AfterFunc(3*time.Second, p.Wake)
	}
}

func (p *Platform) callback(ctx context.Context, url string, ev store.Event) error {
	if url == "" {
		return errors.New("http_callback handler has no callback_url")
	}
	body, _ := json.Marshal(map[string]any{
		"id": ev.ID, "project": ev.Project, "type": ev.Type, "source": ev.Source,
		"payload": json.RawMessage(orJSON(ev.Payload)),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", ev.ID)
	resp, err := p.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("callback answered %d", resp.StatusCode)
	}
	return nil
}

func orJSON(s string) string {
	if json.Valid([]byte(s)) {
		return s
	}
	b, _ := json.Marshal(s)
	return string(b)
}

// scheduler fires due jobs as time events in the same log and queue.
func (p *Platform) scheduler(ctx context.Context) {
	type parsed struct {
		job  config.Job
		cron Cron
	}
	var jobs []parsed
	for _, j := range p.Cfg.Jobs {
		c, err := ParseCron(j.Schedule)
		if err != nil {
			p.Log.Error("bad cron", "job", j.ID, "err", err)
			continue
		}
		jobs = append(jobs, parsed{j, c})
		// Missed-run policy after downtime.
		if last, ok := p.Store.JobLastFired(j.ID); ok && j.MissedRun == "catch_up" && c.Missed(last, time.Now()) {
			p.fire(j, "cron")
		}
	}
	for {
		now := time.Now().UTC()
		var next time.Time
		for _, pj := range jobs {
			if n := pj.cron.Next(now); next.IsZero() || n.Before(next) {
				next = n
			}
		}
		wait := time.Hour
		if !next.IsZero() {
			wait = time.Until(next)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		now = time.Now().UTC()
		for _, pj := range jobs {
			if pj.cron.matches(now) {
				p.fire(pj.job, "cron")
			}
		}
	}
}

func (p *Platform) fire(job config.Job, kind string) {
	_, _, err := p.Store.AppendEvent(store.Event{
		Project: job.Project, Type: kind, Source: job.ID,
		Payload: `{"job":"` + job.ID + `"}`,
	})
	if err != nil {
		p.Log.Error("fire", "job", job.ID, "err", err)
		return
	}
	_ = p.Store.SetJobLastFired(job.ID, time.Now())
	p.Wake()
}

// --- HTTP surface ---

type envelope struct {
	Data any       `json:"data"`
	Page *pageInfo `json:"page,omitempty"`
}
type pageInfo struct {
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
	PageSize   int    `json:"page_size"`
}
type errorBody struct {
	Error struct {
		Code      string            `json:"code"`
		Message   string            `json:"message"`
		Details   map[string]string `json:"details,omitempty"`
		RequestID string            `json:"request_id"`
		Retryable bool              `json:"retryable"`
	} `json:"error"`
}

func (p *Platform) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", p.statusPage)
	mux.HandleFunc("GET /healthz", p.health) // no credential, no data (R-43)
	mux.HandleFunc("POST /hooks/{endpoint}", p.ingest)
	mux.HandleFunc("GET /api/v1/events", p.requireScope("events.read", p.listEvents))
	mux.HandleFunc("POST /api/v1/events/{id}/replay", p.requireScope("events.write", p.replay))
	mux.HandleFunc("GET /api/v1/jobs", p.requireScope("jobs.read", p.listJobs))
	mux.HandleFunc("POST /api/v1/jobs/{id}/run", p.requireScope("jobs.run", p.runJob))
	mux.HandleFunc("GET /api/v1/me", p.me) // capabilities call (R-46)
	mux.HandleFunc("GET /api/v1/metrics", p.requireScope("ops.read", p.metrics))
	mux.HandleFunc("GET /api/v1/openapi.json", p.openAPI) // describes itself (R-45)
	return p.withRequestID(mux)
}

func (p *Platform) withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" {
			id = store.NewID()
		}
		w.Header().Set("X-Request-Id", id) // on every response (R-14)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}

type ctxKey struct{}

func requestID(r *http.Request) string {
	v, _ := r.Context().Value(ctxKey{}).(string)
	return v
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (p *Platform) fail(w http.ResponseWriter, r *http.Request, status int, code, msg string, retryable bool) {
	var b errorBody
	b.Error.Code, b.Error.Message = code, msg
	b.Error.RequestID, b.Error.Retryable = requestID(r), retryable
	writeJSON(w, status, b)
}

func (p *Platform) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, envelope{Data: map[string]string{"status": "ok"}})
}

func (p *Platform) requireScope(scope string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, err := p.Resolver.Resolve(r)
		if errors.Is(err, auth.ErrNoCredential) {
			p.fail(w, r, 401, "UNAUTHENTICATED", "A credential is required.", false)
			return
		}
		if err != nil {
			p.fail(w, r, 401, "UNAUTHENTICATED", "The credential was not accepted.", false)
			return
		}
		if !principal.Has(scope) {
			p.fail(w, r, 403, "FORBIDDEN", "This credential may not do that.", false)
			return
		}
		if !p.allow(principal.Name) {
			w.Header().Set("Retry-After", "60")
			p.fail(w, r, 429, "RATE_LIMITED", "Rate limit is 600 requests per minute per credential.", true)
			return
		}
		next(w, r)
	}
}

func (p *Platform) allow(name string) bool {
	v, _ := p.limits.LoadOrStore(name, &rateWindow{start: time.Now()})
	rw := v.(*rateWindow)
	rw.mu.Lock()
	defer rw.mu.Unlock()
	if time.Since(rw.start) > time.Minute {
		rw.start, rw.count = time.Now(), 0
	}
	rw.count++
	return rw.count <= RatePerMinute
}

// ingest accepts a webhook: verify, append, answer fast. Handlers never
// run in the request path.
func (p *Platform) ingest(w http.ResponseWriter, r *http.Request) {
	ep, ok := p.Cfg.Endpoint(r.PathValue("endpoint"))
	if !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such endpoint.", false)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxPayloadBytes))
	if err != nil {
		p.fail(w, r, 413, "PAYLOAD_TOO_LARGE", "Largest request is 256 KB.", false)
		return
	}
	if ep.SecretEnv != "" {
		secret := os.Getenv(ep.SecretEnv)
		got := strings.TrimPrefix(r.Header.Get("X-Signature"), "sha256=")
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		want := hex.EncodeToString(mac.Sum(nil))
		if secret == "" || !hmac.Equal([]byte(got), []byte(want)) {
			p.fail(w, r, 401, "BAD_SIGNATURE", "The signature did not verify.", false)
			return
		}
	}
	sum := sha256.Sum256(body)
	ev, created, err := p.Store.AppendEvent(store.Event{
		Project: ep.Project, Type: "webhook", Source: ep.Name,
		Payload: string(body), IdempotencyKey: r.Header.Get("Idempotency-Key"),
		BodyHash: hex.EncodeToString(sum[:]),
	})
	if errors.Is(err, store.ErrConflict) {
		p.fail(w, r, 409, "IDEMPOTENCY_CONFLICT", "That Idempotency-Key was used with a different body.", false)
		return
	}
	if err != nil {
		p.fail(w, r, 500, "SERVER_ERROR", "The event could not be recorded.", true)
		return
	}
	p.Wake()
	status := 202 // accepted; work happens async (R-4)
	if !created {
		status = 200 // retry of the same create returns the original (R-25)
	}
	writeJSON(w, status, envelope{Data: map[string]any{"id": ev.ID, "status": ev.Status}})
}

func (p *Platform) listEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	for k := range q {
		switch k {
		case "filter.project", "filter.type", "filter.status", "page_size", "cursor":
		default: // unknown parameters are refused, not ignored (R-23)
			p.fail(w, r, 400, "UNKNOWN_PARAMETER", "Unknown parameter: "+k, false)
			return
		}
	}
	size := DefaultPageSize
	if v := q.Get("page_size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxPageSize {
			p.fail(w, r, 422, "VALIDATION_FAILED", "page_size must be 1 to 50.", false)
			return
		}
		size = n
	}
	f := store.EventFilter{Project: q.Get("filter.project"), Type: q.Get("filter.type"), Status: q.Get("filter.status")}
	var after, snapshot int64
	if c := q.Get("cursor"); c != "" {
		var err error
		after, snapshot, err = decodeCursor(c, f)
		if err != nil {
			p.fail(w, r, 400, "BAD_CURSOR", "The cursor is malformed or belongs to another query.", false)
			return
		}
	}
	events, snapshot, err := p.Store.ListEvents(f, after, snapshot, size+1)
	if err != nil {
		p.fail(w, r, 500, "SERVER_ERROR", "Events could not be read.", true)
		return
	}
	page := &pageInfo{PageSize: size}
	if len(events) > size {
		page.HasMore = true
		page.NextCursor = encodeCursor(events[size-1].Seq, snapshot, f)
		events = events[:size]
	}
	if events == nil {
		events = []store.Event{}
	}
	writeJSON(w, 200, envelope{Data: events, Page: page})
}

// Cursors are opaque and tied to the query and snapshot (R-18); they hold
// no record values.
func encodeCursor(after, snapshot int64, f store.EventFilter) string {
	raw := fmt.Sprintf("%d:%d:%s", after, snapshot, queryHash(f))
	return hex.EncodeToString([]byte(raw))
}
func decodeCursor(c string, f store.EventFilter) (int64, int64, error) {
	b, err := hex.DecodeString(c)
	if err != nil {
		return 0, 0, err
	}
	parts := strings.Split(string(b), ":")
	if len(parts) != 3 || parts[2] != queryHash(f) {
		return 0, 0, errors.New("cursor does not match query")
	}
	after, e1 := strconv.ParseInt(parts[0], 10, 64)
	snap, e2 := strconv.ParseInt(parts[1], 10, 64)
	return after, snap, errors.Join(e1, e2)
}
func queryHash(f store.EventFilter) string {
	sum := sha256.Sum256([]byte(f.Project + "|" + f.Type + "|" + f.Status))
	return hex.EncodeToString(sum[:8])
}

func (p *Platform) replay(w http.ResponseWriter, r *http.Request) {
	if err := p.Store.Replay(r.PathValue("id")); err != nil {
		p.fail(w, r, 404, "NOT_FOUND", "No finished event with that id.", false)
		return
	}
	p.Wake()
	writeJSON(w, 202, envelope{Data: map[string]string{"status": "pending"}})
}

func (p *Platform) listJobs(w http.ResponseWriter, r *http.Request) {
	type jobView struct {
		config.Job
		LastFiredAt string `json:"last_fired_at,omitempty"`
	}
	out := []jobView{}
	for _, j := range p.Cfg.Jobs {
		v := jobView{Job: j}
		if t, ok := p.Store.JobLastFired(j.ID); ok {
			v.LastFiredAt = t.Format(time.RFC3339)
		}
		out = append(out, v)
	}
	writeJSON(w, 200, envelope{Data: out, Page: &pageInfo{PageSize: len(out)}})
}

func (p *Platform) runJob(w http.ResponseWriter, r *http.Request) {
	job, ok := p.Cfg.Job(r.PathValue("id"))
	if !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such job.", false)
		return
	}
	p.fire(job, "manual")
	writeJSON(w, 202, envelope{Data: map[string]string{"status": "pending"}})
}

func (p *Platform) me(w http.ResponseWriter, r *http.Request) {
	principal, err := p.Resolver.Resolve(r)
	if err != nil {
		p.fail(w, r, 401, "UNAUTHENTICATED", "A credential is required.", false)
		return
	}
	writeJSON(w, 200, envelope{Data: principal})
}

func (p *Platform) metrics(w http.ResponseWriter, r *http.Request) {
	counts, err := p.Store.Counts()
	if err != nil {
		p.fail(w, r, 500, "SERVER_ERROR", "Metrics could not be read.", true)
		return
	}
	writeJSON(w, 200, envelope{Data: map[string]any{"events": counts}})
}

func (p *Platform) openAPI(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"openapi": "3.1.0",
		"info":    map[string]string{"title": "NoCodeREST Lite", "version": "0.1.0"},
		"paths": map[string]any{
			"/hooks/{endpoint}":          map[string]string{"post": "Webhook ingest (signature + Idempotency-Key)"},
			"/api/v1/events":             map[string]string{"get": "List events; filter.project/type/status, cursor paging 20 default, 50 max"},
			"/api/v1/events/{id}/replay": map[string]string{"post": "Replay a finished event"},
			"/api/v1/jobs":               map[string]string{"get": "List cron jobs"},
			"/api/v1/jobs/{id}/run":      map[string]string{"post": "Run a job now"},
			"/api/v1/me":                 map[string]string{"get": "Who this credential is and its scopes"},
			"/api/v1/metrics":            map[string]string{"get": "Event counts by status"},
			"/healthz":                   map[string]string{"get": "Health, no credential, no data"},
		},
	})
}

package platform

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

// secretOf is the secret a webhook checks: the stored one, or else the
// environment variable an older definition names.
func (p *Platform) secretOf(ep config.Endpoint) string {
	if s := p.Defs.Secret(ep.Name); s != "" {
		return s
	}
	if ep.SecretEnv != "" {
		return os.Getenv(ep.SecretEnv)
	}
	return ""
}

// verified checks a delivery the way its sender can prove itself. Without a
// secret nothing verifies.
func (p *Platform) verified(r *http.Request, ep config.Endpoint, body []byte) bool {
	if ep.VerifyMode() == "none" {
		return true
	}
	secret := p.secretOf(ep)
	if secret == "" {
		return false
	}
	same := func(got string) bool { return subtle.ConstantTimeCompare([]byte(got), []byte(secret)) == 1 }
	switch ep.VerifyMode() {
	case "signature":
		return signed(r, secret, body)
	case "telegram":
		return same(r.Header.Get("X-Telegram-Bot-Api-Secret-Token"))
	case "address":
		return same(r.PathValue("token"))
	}
	return false
}

// signed checks an HMAC-SHA256 of the body, in GitHub's header or X-Signature.
func signed(r *http.Request, secret string, body []byte) bool {
	header := r.Header.Get("X-Hub-Signature-256")
	if header == "" {
		header = r.Header.Get("X-Signature")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	want := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.TrimPrefix(header, "sha256=")), []byte(want))
}

// ingest accepts a webhook: verify, append, answer fast. Handlers never
// run in the request path.
func (p *Platform) ingest(w http.ResponseWriter, r *http.Request) {
	ep, ok := p.Defs.Webhook(r.PathValue("endpoint"))
	if !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such endpoint.", false)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxPayloadBytes))
	if err != nil {
		p.fail(w, r, 413, "PAYLOAD_TOO_LARGE", "Largest request is 256 KB.", false)
		return
	}
	if !p.verified(r, ep, body) {
		p.fail(w, r, 401, "BAD_SIGNATURE", "The delivery did not verify.", false)
		return
	}
	// Counted after the check, so forged requests cannot use up a real
	// sender's allowance.
	if !p.allow("hook:" + ep.Name) {
		p.tooMany(w, r, "Too many deliveries to this webhook. Try again in a minute.")
		return
	}
	idempotency := r.Header.Get("Idempotency-Key")
	if idempotency == "" {
		idempotency = r.Header.Get("X-GitHub-Delivery")
	}
	sum := sha256.Sum256(body)
	ev, created, err := p.Store.AppendEvent(store.Event{
		Project: ep.Project, Type: "webhook", Source: ep.Name,
		Payload: string(body), IdempotencyKey: idempotency,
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
	status := 202 // accepted; work happens async
	if !created {
		status = 200 // retry of the same create returns the original
	}
	writeJSON(w, status, envelope{Data: map[string]any{"id": ev.ID, "status": ev.Status}})
}

// pageSize reads page_size, or answers and reports false.
func (p *Platform) pageSize(w http.ResponseWriter, r *http.Request) (int, bool) {
	v := r.URL.Query().Get("page_size")
	if v == "" {
		return DefaultPageSize, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > MaxPageSize {
		p.fail(w, r, 422, "VALIDATION_FAILED", "page_size must be 1 to 50.", false)
		return 0, false
	}
	return n, true
}

// known refuses unknown query parameters rather than ignoring them.
func (p *Platform) known(w http.ResponseWriter, r *http.Request, names ...string) bool {
next:
	for k := range r.URL.Query() {
		for _, n := range names {
			if k == n {
				continue next
			}
		}
		p.fail(w, r, 400, "UNKNOWN_PARAMETER", "Unknown parameter: "+k, false)
		return false
	}
	return true
}

func (p *Platform) listEvents(w http.ResponseWriter, r *http.Request) {
	if !p.known(w, r, "filter.project", "filter.type", "filter.status", "page_size", "cursor") {
		return
	}
	size, ok := p.pageSize(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := store.EventFilter{Project: q.Get("filter.project"), Type: q.Get("filter.type"), Status: q.Get("filter.status")}
	if mine := project(r); mine != "" {
		if f.Project != "" && p.outside(r, f.Project) {
			p.forbidden(w, r)
			return
		}
		f.Project = mine
	}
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
		p.failed(w, r, err)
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

// Cursors are opaque and tied to the query and snapshot; they hold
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

// ownEvent finds an event this credential may act on, or answers 404.
func (p *Platform) ownEvent(w http.ResponseWriter, r *http.Request) (store.Event, bool) {
	ev, err := p.Store.EventByID(r.PathValue("id"))
	if err != nil || p.outside(r, ev.Project) {
		p.fail(w, r, 404, "NOT_FOUND", "No event with that id.", false)
		return ev, false
	}
	return ev, true
}

func (p *Platform) getEvent(w http.ResponseWriter, r *http.Request) {
	if ev, ok := p.ownEvent(w, r); ok {
		writeJSON(w, 200, envelope{Data: ev})
	}
}

func (p *Platform) replay(w http.ResponseWriter, r *http.Request) {
	ev, ok := p.ownEvent(w, r)
	if !ok {
		return
	}
	if err := p.Store.Replay(ev.ID); err != nil {
		p.fail(w, r, 404, "NOT_FOUND", "No finished event with that id.", false)
		return
	}
	p.Wake()
	writeJSON(w, 202, envelope{Data: map[string]string{"status": "pending"}})
}

func (p *Platform) deleteEvent(w http.ResponseWriter, r *http.Request) {
	ev, ok := p.ownEvent(w, r)
	if !ok {
		return
	}
	if err := p.Store.DeleteEvent(ev.ID); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

func (p *Platform) metrics(w http.ResponseWriter, r *http.Request) {
	counts, err := p.Store.Counts(project(r))
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: map[string]any{"events": counts}})
}

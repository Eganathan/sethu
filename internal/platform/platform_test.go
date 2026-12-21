package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/definitions"
	"github.com/Eganathan/sethu/internal/projects"
	"github.com/Eganathan/sethu/internal/store"
)

func testPlatform(t *testing.T) (*Platform, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := config.Default()
	cfg.MaxAttempts = 2
	cfg.DBPath = filepath.Join(dir, "test.db")
	cfg.Endpoints = []config.Endpoint{{Name: "github", Project: "tools", Handler: "log", AllowUnsigned: true}}
	cfg.Jobs = []config.Job{{ID: "daily-check", Project: "tools", Schedule: "0 9 * * *", MissedRun: "catch_up", Handler: "log"}}
	prj, err := projects.Open(filepath.Join(dir, "projects.json"))
	if err != nil {
		t.Fatal(err)
	}
	defs, err := definitions.Open(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = prj.Adopt("tools")
	p := New(cfg, st, prj, defs)
	plain, hash := auth.NewAPIKey()
	if err := st.CreateKey(store.APIKey{Name: "test", Project: "tools",
		Scopes: "events.read,events.write,jobs.read,jobs.run,ops.read", KeyHash: hash}); err != nil {
		t.Fatal(err)
	}
	return p, plain
}

func TestIngestIdempotency(t *testing.T) {
	p, _ := testPlatform(t)
	h := p.Handler()
	send := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/hooks/github", strings.NewReader(body))
		req.Header.Set("Idempotency-Key", "k1")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := send(`{"a":1}`); rec.Code != 202 {
		t.Fatalf("first ingest: %d %s", rec.Code, rec.Body)
	}
	if rec := send(`{"a":1}`); rec.Code != 200 { // same key+body: original, no second record
		t.Fatalf("retry ingest: %d %s", rec.Code, rec.Body)
	}
	if rec := send(`{"a":2}`); rec.Code != 409 { // same key, different body
		t.Fatalf("conflict ingest: %d %s", rec.Code, rec.Body)
	}
	counts, _ := p.Store.Counts("")
	if counts["pending"] != 1 {
		t.Fatalf("want 1 pending event, got %v", counts)
	}
}

func TestAuthScopeDenial(t *testing.T) {
	p, key := testPlatform(t)
	h := p.Handler()
	// No credential -> 401; wrong scope -> 403.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/events", nil))
	if rec.Code != 401 {
		t.Fatalf("no credential: %d", rec.Code)
	}
	plain, hash := auth.NewAPIKey()
	_ = p.Store.CreateKey(store.APIKey{Name: "narrow", Project: "tools", Scopes: "jobs.read", KeyHash: hash})
	req := httptest.NewRequest("GET", "/api/v1/events", nil)
	req.Header.Set("X-API-Key", plain)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("wrong scope: %d %s", rec.Code, rec.Body)
	}
	req = httptest.NewRequest("GET", "/api/v1/events", nil)
	req.Header.Set("X-API-Key", key)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("right scope: %d %s", rec.Code, rec.Body)
	}
	var env struct {
		Data []json.RawMessage `json:"data"`
		Page *pageInfo         `json:"page"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Page == nil {
		t.Fatalf("envelope: %v %s", err, rec.Body)
	}
	// Unknown parameter refused.
	req = httptest.NewRequest("GET", "/api/v1/events?bogus=1", nil)
	req.Header.Set("X-API-Key", key)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatalf("unknown param: %d", rec.Code)
	}
}

func TestRetryDeadLetterAndReplay(t *testing.T) {
	p, _ := testPlatform(t)
	// Endpoint with a callback that always fails.
	define(t, p, config.Endpoint{Name: "bad", Project: "tools", AllowUnsigned: true, Handler: "http_callback", CallbackURL: "http://127.0.0.1:1/never"})
	ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "webhook", Source: "bad", Payload: "{}"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for i := 0; i < 2; i++ { // MaxAttempts=2
		claimed, ok, err := p.Store.ClaimNext()
		if err != nil || !ok {
			// Second claim may wait for backoff; force due by replaying time via direct fail path.
			t.Fatalf("claim %d: ok=%v err=%v", i, ok, err)
		}
		p.handle(ctx, claimed)
		forceDue(t, p, ev.ID)
	}
	got, _ := p.Store.EventByID(ev.ID)
	if got.Status != "dead" || got.Attempts != 2 {
		t.Fatalf("want dead after 2 attempts, got %+v", got)
	}
	if err := p.Store.Replay(ev.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = p.Store.EventByID(ev.ID)
	if got.Status != "pending" || got.Attempts != 0 {
		t.Fatalf("replay: %+v", got)
	}
}

func forceDue(t *testing.T, p *Platform, id string) {
	t.Helper()
	// Reach the DB through a fresh claim cycle: set next_attempt_at in the past
	// via the store's Fail bookkeeping is internal, so use a tiny wait instead
	// if the event is pending with a future retry time.
	got, _ := p.Store.EventByID(id)
	if got.Status == "pending" && got.NextAttemptAt != "" {
		if when, err := time.Parse(time.RFC3339, got.NextAttemptAt); err == nil {
			if d := time.Until(when); d > 0 && d < 5*time.Second {
				time.Sleep(d + 100*time.Millisecond)
			}
		}
	}
}

func TestCronNextAndCatchUp(t *testing.T) {
	c, err := ParseCron("0 9 * * *")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	want := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	if got := c.Next(from); !got.Equal(want) {
		t.Fatalf("next: got %v want %v", got, want)
	}
	// Downtime spanning a fire time counts as missed (catch-up policy input).
	if !c.Missed(time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC), from) {
		t.Fatal("expected missed run")
	}
	if c.Missed(from, from.Add(time.Hour)) {
		t.Fatal("unexpected missed run")
	}
	if _, err := ParseCron("99 * * * *"); err == nil {
		t.Fatal("out-of-range cron accepted")
	}
}

func TestMigrationIdempotence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	for i := 0; i < 3; i++ { // reopening re-runs migrations; must be a no-op
		st, err := store.Open(path)
		if err != nil {
			t.Fatalf("open %d: %v", i, err)
		}
		if _, _, err := st.AppendEvent(store.Event{Project: "p", Type: "manual", Source: "test"}); err != nil {
			t.Fatal(err)
		}
		st.Close()
	}
}

func TestHealth(t *testing.T) {
	p, _ := testPlatform(t)
	h := p.Handler()
	for _, path := range []string{"/healthz"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		if rec.Header().Get("X-Request-Id") == "" {
			t.Fatalf("%s: missing request id", path)
		}
	}
}

// define adds a webhook the way a test needs it.
func define(t *testing.T, p *Platform, e config.Endpoint) {
	t.Helper()
	_ = p.Defs.DeleteWebhook(e.Name)
	if err := p.Defs.PutWebhook(e, true); err != nil {
		t.Fatal(err)
	}
}

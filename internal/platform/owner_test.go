package platform

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

func call(h http.Handler, method, path, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestFrontDoor(t *testing.T) {
	p, _ := testPlatform(t)
	h := p.Handler()
	// Without a key, only the health check answers; unknown addresses reveal nothing.
	for _, path := range []string{"/api/v1/projects", "/api/v1/me", "/api/v1/openapi.json", "/nothing-here"} {
		if rec := call(h, "GET", path, "", ""); rec.Code != 401 {
			t.Fatalf("%s without a key: %d", path, rec.Code)
		}
	}
	if rec := call(h, "GET", "/healthz", "", ""); rec.Code != 200 {
		t.Fatalf("health: %d", rec.Code)
	}
	// An unclean path cannot walk out of an open prefix.
	if rec := call(h, "GET", "/ui/../api/v1/projects", "", ""); rec.Code == 200 {
		t.Fatalf("path walk: %d %s", rec.Code, rec.Body)
	}
}

func TestWrongKeysAreSlowedButTheRightOneWorks(t *testing.T) {
	p, key := testPlatform(t)
	h := p.Handler()
	last := 0
	for range failuresPerMinute + 1 {
		last = call(h, "GET", "/api/v1/me", "sethu_wrong", "").Code
	}
	if last != 429 {
		t.Fatalf("many wrong keys: %d", last)
	}
	if rec := call(h, "GET", "/api/v1/me", key, ""); rec.Code != 200 {
		t.Fatalf("right key after wrong ones: %d", rec.Code)
	}
}

func TestOwnerKeyRotation(t *testing.T) {
	p, _ := testPlatform(t)
	h := p.Handler()
	first, err := auth.RotateOwner(p.Store)
	if err != nil {
		t.Fatal(err)
	}
	rec := call(h, "POST", "/api/v1/owner/key", first, "")
	if rec.Code != 201 {
		t.Fatalf("rotate: %d %s", rec.Code, rec.Body)
	}
	second := strings.Split(strings.Split(rec.Body.String(), `"key":"`)[1], `"`)[0]
	if rec := call(h, "GET", "/api/v1/projects", first, ""); rec.Code != 401 {
		t.Fatalf("old key still works: %d", rec.Code)
	}
	if rec := call(h, "GET", "/api/v1/projects", second, ""); rec.Code != 200 {
		t.Fatalf("new key: %d", rec.Code)
	}
}

func TestProjectKeyCannotManageProjects(t *testing.T) {
	p, _ := testPlatform(t)
	plain, hash := auth.NewAPIKey()
	// Even a key that names the owner scope stays held to its project.
	_ = p.Store.CreateKey(store.APIKey{Name: "sneaky", Project: "tools", Scopes: "owner", KeyHash: hash})
	h := p.Handler()
	if rec := call(h, "GET", "/api/v1/projects", plain, ""); rec.Code != 403 {
		t.Fatalf("list: %d", rec.Code)
	}
	if rec := call(h, "POST", "/api/v1/owner/key", plain, ""); rec.Code != 403 {
		t.Fatalf("rotate: %d", rec.Code)
	}
}

func TestProjects(t *testing.T) {
	p, _ := testPlatform(t)
	key, _ := auth.RotateOwner(p.Store)
	h := p.Handler()
	for body, want := range map[string]int{
		`{"name":"Bad Name"}`: 422, `{"name":"x"}`: 422, `{"nom":"abc"}`: 400, `not json`: 400,
	} {
		if rec := call(h, "POST", "/api/v1/projects", key, body); rec.Code != want {
			t.Fatalf("%s: %d want %d", body, rec.Code, want)
		}
	}
	if rec := call(h, "POST", "/api/v1/projects", key, `{"name":"demo"}`); rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if rec := call(h, "POST", "/api/v1/projects", key, `{"name":"demo"}`); rec.Code != 409 {
		t.Fatalf("duplicate: %d", rec.Code)
	}
}

func TestUIServesOnlyItsFiles(t *testing.T) {
	p, _ := testPlatform(t)
	dir := t.TempDir()
	for name, body := range map[string]string{"index.html": "<p>hi</p>", ".env": "SECRET", "assets/app.js": "1"} {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700)
		_ = os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600)
	}
	p.Cfg.UIDir = dir
	h := p.Handler()
	for path, want := range map[string]int{
		"/ui/": 200, "/ui/assets/app.js": 200, "/": 302, "/ui/.env": 404, "/ui/assets/": 404, "/ui/assets": 404,
	} {
		if rec := call(h, "GET", path, "", ""); rec.Code != want {
			t.Fatalf("%s: %d want %d", path, rec.Code, want)
		}
	}
	if rec := call(h, "GET", "/ui/", "", ""); rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("no content security policy on the UI")
	}
}

func TestRetryRunsWithoutPolling(t *testing.T) {
	p, _ := testPlatform(t)
	_ = p.Defs.DeleteJob("daily-check")
	p.Cfg.Workers = 1
	define(t, p, config.Endpoint{Name: "bad", Project: "tools", AllowUnsigned: true, Handler: "http_callback", CallbackURL: "http://127.0.0.1:1/never"})
	ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "webhook", Source: "bad", Payload: "{}"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	// The second and last attempt is due about 2s later, with nothing to wake
	// the worker but its own alarm.
	for i := 0; i < 250; i++ {
		if got, _ := p.Store.EventByID(ev.ID); got.Status == "dead" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the retry never ran")
}

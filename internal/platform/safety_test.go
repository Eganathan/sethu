package platform

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

func post(h http.Handler, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWebhookSignature(t *testing.T) {
	p, _ := testPlatform(t)
	define(t, p, config.Endpoint{Name: "github", Project: "tools", Handler: "log", SecretEnv: "TEST_HOOK_SECRET"})
	t.Setenv("TEST_HOOK_SECRET", "s3cret")
	h := p.Handler()
	body := `{"a":1}`
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write([]byte(body))
	good := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	for name, headers := range map[string]map[string]string{
		"none": nil, "wrong": {"X-Hub-Signature-256": "sha256=00"},
	} {
		if rec := post(h, "/hooks/github", body, headers); rec.Code != 401 {
			t.Fatalf("%s signature: %d", name, rec.Code)
		}
	}
	github := map[string]string{"X-Hub-Signature-256": good, "X-GitHub-Delivery": "d1"}
	if rec := post(h, "/hooks/github", body, github); rec.Code != 202 {
		t.Fatalf("GitHub signature: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, "/hooks/github", body, github); rec.Code != 200 {
		t.Fatalf("GitHub redelivery must not add an event: %d", rec.Code)
	}
	if rec := post(h, "/hooks/github", body, map[string]string{"X-Signature": good}); rec.Code != 202 {
		t.Fatalf("X-Signature: %d", rec.Code)
	}
}

func TestEndpointWithoutSecretIsRefused(t *testing.T) {
	p, _ := testPlatform(t)
	define(t, p, config.Endpoint{Name: "open", Project: "tools", Handler: "log"})
	if rec := post(p.Handler(), "/hooks/open", "{}", nil); rec.Code != 401 {
		t.Fatalf("unsigned: %d", rec.Code)
	}
	bad := config.Config{Endpoints: []config.Endpoint{{Name: "open", Project: "tools", Handler: "log"}}}
	if err := bad.Validate(); err == nil {
		t.Fatal("config with an unprotected endpoint accepted")
	}
}

func TestWebhookRateLimit(t *testing.T) {
	p, _ := testPlatform(t)
	h := p.Handler()
	p.limits.Store("hook:github", &rateWindow{start: time.Now(), count: RatePerMinute})
	rec := post(h, "/hooks/github", "{}", nil)
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("over the limit: %d", rec.Code)
	}
}

func TestKeyStaysInItsProject(t *testing.T) {
	p, _ := testPlatform(t)
	if err := p.Defs.PutJob(config.Job{ID: "other-job", Project: "other", Schedule: "0 9 * * *", MissedRun: "skip", Handler: "log"}, true); err != nil {
		t.Fatal(err)
	}
	theirs, _, err := p.Store.AppendEvent(store.Event{Project: "other", Type: "manual", Source: "x", Payload: `{"secret":1}`})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Store.Complete(theirs.ID); err != nil {
		t.Fatal(err)
	}
	plain, hash := auth.NewAPIKey()
	_ = p.Store.CreateKey(store.APIKey{Name: "tools-key", Project: "tools",
		Scopes: "events.read,events.write,jobs.read,jobs.run,ops.read", KeyHash: hash})
	h := p.Handler()
	call := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-API-Key", plain)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := call("GET", "/api/v1/events"); strings.Contains(rec.Body.String(), theirs.ID) {
		t.Fatalf("list leaked another project: %s", rec.Body)
	}
	if rec := call("GET", "/api/v1/events?filter.project=other"); rec.Code != 403 {
		t.Fatalf("filter on another project: %d", rec.Code)
	}
	if rec := call("POST", "/api/v1/events/"+theirs.ID+"/replay"); rec.Code != 404 {
		t.Fatalf("replay of another project: %d", rec.Code)
	}
	if rec := call("POST", "/api/v1/jobs/other-job/run"); rec.Code != 404 {
		t.Fatalf("run of another project's job: %d", rec.Code)
	}
	if rec := call("GET", "/api/v1/jobs"); strings.Contains(rec.Body.String(), "other-job") {
		t.Fatalf("jobs leaked: %s", rec.Body)
	}
	if rec := call("GET", "/api/v1/metrics"); !strings.Contains(rec.Body.String(), `"done":0`) {
		t.Fatalf("metrics counted another project: %s", rec.Body)
	}
}

func TestInterruptedEventRunsAfterRestart(t *testing.T) {
	p, _ := testPlatform(t)
	_ = p.Defs.DeleteJob("daily-check")
	ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "webhook", Source: "github", Payload: "{}"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := p.Store.ClaimNext(); !ok { // claimed, then the process "dies"
		t.Fatal("no claim")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for i := 0; i < 100; i++ {
		if got, _ := p.Store.EventByID(ev.ID); got.Status == "done" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("interrupted event never ran again")
}

package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIDomain(t *testing.T) {
	p, me, do := posts(t)
	h := p.Handler()
	do(422, "PATCH", "/api/v1/settings", `{"api_domain":"https://api.example.com"}`, me)
	do(422, "PATCH", "/api/v1/settings", `{"api_domain":"example.com"}`, me) // the host in use
	do(200, "PATCH", "/api/v1/settings", `{"api_domain":"api.example.com"}`, me)
	do(201, "POST", "/api/v1/projects", `{"name":"other"}`, me)
	do(201, "POST", "/api/v1/projects/tools/webhooks", `{"name":"ping","handler":"log","verify":"address"}`, me)
	appKey := field(do(201, "POST", "/api/v1/projects/tools/keys", `{"name":"app","scopes":["data.read","data.write","store.read","store.write","jobs.run"]}`, me), "key").(string)
	ask := func(host, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = host
		if host == "vps.example.com" {
			req.Header.Set("X-API-Key", me["X-API-Key"])
		} else {
			req.Header.Set("X-API-Key", appKey)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	const api = "api.example.com:443"
	want := func(code int, method, path, body string) string {
		t.Helper()
		rec := ask(api, method, path, body)
		if rec.Code != code {
			t.Fatalf("%s %s: %d want %d: %s", method, path, rec.Code, code, rec.Body)
		}
		return rec.Body.String()
	}
	made := want(201, "POST", "/tools/v1/posts", `{"title":"short"}`)
	id := strings.Split(strings.Split(made, `"id":"`)[1], `"`)[0]
	want(200, "GET", "/tools/v1/posts/"+id, "")
	want(200, "PUT", "/tools/store/a/b", `{"value":1}`)
	want(200, "GET", "/tools/store", "")
	want(202, "POST", "/tools/jobs/daily-check/run", "")
	want(200, "GET", "/healthz", "")
	if s := want(200, "GET", "/tools/docs", ""); !strings.Contains(s, "https://api.example.com/tools/v1/posts") || strings.Contains(s, "/api/v1/tools/posts") {
		t.Fatalf("docs should show the short addresses: %s", s)
	}
	// Nothing else is there: not the UI, not management, not another project's.
	for _, path := range []string{"/", "/ui/", "/api/v1/projects", "/api/v1/system", "/api/v1/tools/posts", "/hooks/ping",
		"/other/hooks/ping", "/other/jobs/daily-check/run", "/telegram/commands", "/tools/keys"} {
		if rec := ask(api, "GET", path, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("%s on the API domain: %d", path, rec.Code)
		}
	}
	// The owner key is refused there, and still works elsewhere.
	for _, path := range []string{"/tools/v1/posts", "/tools/store", "/tools/docs"} {
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "api.example.com"
		req.Header.Set("X-API-Key", me["X-API-Key"])
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 401 {
			t.Fatalf("the owner key worked on the API domain: %s %d", path, rec.Code)
		}
	}

	// Without a key, the same rules as everywhere.
	req := httptest.NewRequest("GET", "/tools/v1/posts", nil)
	req.Host = api
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("no key: %d", rec.Code)
	}
	// The long addresses still work on every other name.
	if rec := ask("vps.example.com", "GET", "/api/v1/tools/posts", ""); rec.Code != 200 {
		t.Fatalf("long address: %d", rec.Code)
	}
}

package platform

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/store"
)

func TestAI(t *testing.T) {
	p, noScope := testPlatform(t)
	plain, hash := auth.NewAPIKey()
	if err := p.Store.CreateKey(store.APIKey{Name: "smriti", Project: "tools", Scopes: "ai.use", KeyHash: hash}); err != nil {
		t.Fatal(err)
	}
	const secret = "test-gemini-key-000000000000"
	var sent map[string]any
	status, reply := 200, `{"model":"gemini-helium","status":"completed","steps":[{"type":"thought"},{"type":"model_output","content":[{"type":"text","text":"ready"}]}],"usage":{"total_input_tokens":3,"total_output_tokens":1,"total_thought_tokens":4}}`
	stand := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.URL.Path != "/v1beta/interactions" && r.URL.Path != "/v1beta/decisions") || r.Header.Get("x-goog-api-key") != secret {
			t.Errorf("unexpected call %s", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &sent)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	defer stand.Close()
	p.GeminiAPI = stand.URL
	h := p.Handler()
	ask := func(key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1/ai", strings.NewReader(body))
		req.Header.Set("X-API-Key", key)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := ask(noScope, `{"prompt":"hi"}`); rec.Code != 403 {
		t.Fatalf("a key without ai.use: %d %s", rec.Code, rec.Body)
	}
	if rec := ask(plain, `{"prompt":"hi"}`); rec.Code != 409 {
		t.Fatalf("no model key saved: %d %s", rec.Code, rec.Body)
	}
	if err := p.Defs.SetNamedSecret(geminiKey, secret); err != nil {
		t.Fatal(err)
	}
	s := p.Defs.Settings()
	s.AIPerDay = 2
	if err := p.Defs.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	rec := ask(plain, `{"prompt":"hi","system":"be short"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"text":"ready"`) || !strings.Contains(rec.Body.String(), `"output_tokens":5`) {
		t.Fatalf("answer: %d %s", rec.Code, rec.Body)
	}
	if sent["store"] != false || sent["model"] != aiModel || sent["input"] != "hi" || sent["system_instruction"] != "be short" {
		t.Fatalf("sent %v", sent)
	}
	if c, _ := sent["generation_config"].(map[string]any); c["thinking_level"] != "low" || c["max_output_tokens"] != float64(aiOutputTokens) {
		t.Fatalf("generation config %v", c)
	}
	status, reply = 400, `{"error":{"message":"bad key `+secret+`"}}`
	if rec := ask(plain, `{"prompt":"hi"}`); rec.Code != 502 || strings.Contains(rec.Body.String(), secret) {
		t.Fatalf("a refusal must not carry the key: %d %s", rec.Code, rec.Body)
	}
	if rec := ask(plain, `{"prompt":"hi"}`); rec.Code != 429 {
		t.Fatalf("over the daily limit: %d %s", rec.Code, rec.Body)
	}

	s.AIPerDay = 10
	if err := p.Defs.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	status, reply = 429, `{"error":{"message":"quota"}}`
	if rec := ask(plain, `{"prompt":"hi"}`); rec.Code != 429 || !strings.Contains(rec.Body.String(), "PROVIDER_LIMIT") {
		t.Fatalf("the provider's limit: %d %s", rec.Code, rec.Body)
	}
	status, reply = 200, `{"answers":{"urgent":{"type":"noul","noul":0.9,"confidence":0.9}},"usage":{"total_input_tokens":12}}`
	decide := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1/ai/decide", strings.NewReader(body))
		req.Header.Set("X-API-Key", plain)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := decide(`{"input":"the site is down"}`); rec.Code != 422 {
		t.Fatalf("no questions: %d %s", rec.Code, rec.Body)
	}
	rec = decide(`{"input":"the site is down","questions":{"urgent":{"type":"noul","instructions":"Is this urgent?"}}}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"noul":0.9`) || sent["model"] != decisionModel {
		t.Fatalf("decision: %d %s %v", rec.Code, rec.Body, sent)
	}
}

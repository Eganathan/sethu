package platform

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/Eganathan/sethu/internal/auth"
)

func TestSignInCodeByTelegram(t *testing.T) {
	p, _ := testPlatform(t)
	var mu sync.Mutex
	sent := ""
	bot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		sent = string(body)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer bot.Close()
	p.TelegramAPI = bot.URL
	owner, err := auth.RotateOwner(p.Store)
	if err != nil {
		t.Fatal(err)
	}
	h := p.Handler()
	do := func(want int, method, path, key, body string) map[string]any {
		t.Helper()
		rec := call(h, method, path, key, body)
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		var out struct {
			Data map[string]any `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Data
	}
	code := func() string {
		mu.Lock()
		defer mu.Unlock()
		m := regexp.MustCompile(`code: (\d{6})`).FindStringSubmatch(sent)
		if m == nil {
			t.Fatalf("no code in %s", sent)
		}
		return m[1]
	}

	do(409, "POST", "/api/v1/owner/2fa", owner, `{}`) // no Telegram yet
	do(200, "PATCH", "/api/v1/settings", owner, `{"telegram_token":"123456:test-token-abc","telegram_chat":"-100123"}`)
	do(409, "POST", "/api/v1/owner/2fa", owner, `{}`) // a group would show the code to others
	do(200, "PATCH", "/api/v1/settings", owner, `{"telegram_chat":"424242"}`)

	// Off: the key signs in by itself.
	if got := do(200, "POST", "/api/v1/signin", owner, `{}`); got["key"] != owner {
		t.Fatalf("sign-in with no code: %v", got)
	}
	do(200, "POST", "/api/v1/owner/2fa", owner, `{}`)
	do(422, "POST", "/api/v1/owner/2fa", owner, `{"code":"abc"}`)
	do(200, "GET", "/api/v1/me", owner, "") // still off until a code is right
	session, _ := do(200, "POST", "/api/v1/owner/2fa", owner, `{"code":"`+code()+`"}`)["key"].(string)
	do(200, "GET", "/api/v1/projects", session, "")

	// On: the key alone opens nothing.
	do(401, "GET", "/api/v1/projects", owner, "")
	do(401, "GET", "/api/v1/me", owner, "")
	do(401, "POST", "/api/v1/signin", "sethu_wrong", `{}`)

	p.codes.sentAt = p.codes.sentAt.Add(-codeWait)
	if got := do(200, "POST", "/api/v1/signin", owner, `{}`); got["code_sent"] != true || got["key"] != nil {
		t.Fatalf("asking for a code: %v", got)
	}
	right := code()
	wrong := "000000"
	if right == wrong {
		wrong = "111111"
	}
	do(422, "POST", "/api/v1/signin", owner, `{"code":"`+wrong+`"}`)
	second, _ := do(200, "POST", "/api/v1/signin", owner, `{"code":"`+right+`"}`)["key"].(string)
	if !strings.HasPrefix(second, "sethu_") || second == owner {
		t.Fatalf("session: %q", second)
	}
	do(422, "POST", "/api/v1/signin", owner, `{"code":"`+right+`"}`) // once only

	// Five wrong tries spend a code.
	p.codes.sentAt = p.codes.sentAt.Add(-codeWait)
	do(200, "POST", "/api/v1/signin", owner, `{}`)
	right = code()
	for range codeTries {
		do(422, "POST", "/api/v1/signin", owner, `{"code":"x"}`)
	}
	do(422, "POST", "/api/v1/signin", owner, `{"code":"`+right+`"}`)

	// Signing out ends that session only.
	do(204, "DELETE", "/api/v1/owner/session", second, "")
	do(401, "GET", "/api/v1/me", second, "")
	do(200, "GET", "/api/v1/me", session, "")

	// Off again: the key works, as before.
	do(204, "DELETE", "/api/v1/owner/2fa", session, "")
	do(200, "GET", "/api/v1/me", owner, "")
	do(200, "GET", "/api/v1/me", session, "") // whoever turned it off stays in
}

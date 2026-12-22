package platform

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/store"
)

func TestAnnounce(t *testing.T) {
	p, plain := testPlatform(t) // a project key without the permission
	var sent []string
	fail := false
	bot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if fail {
			_, _ = w.Write([]byte(`{"ok":false,"description":"bot is not an admin"}`))
			return
		}
		sent = append(sent, string(body))
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer bot.Close()
	p.TelegramAPI = bot.URL
	owner, err := auth.RotateOwner(p.Store)
	if err != nil {
		t.Fatal(err)
	}
	agent, hash := auth.NewAPIKey()
	if err := p.Store.CreateKey(store.APIKey{Name: "agent", Project: "tools", Scopes: "announce.send", KeyHash: hash}); err != nil {
		t.Fatal(err)
	}
	h := p.Handler()
	do := func(want int, method, path, key, body string) string {
		t.Helper()
		rec := call(h, method, path, key, body)
		if rec.Code != want {
			t.Fatalf("%s %s %s: %d %s", method, path, body, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	const at = "/api/v1/announce"

	do(409, "POST", at, agent, `{"text":"hello"}`) // not added yet
	do(422, "PATCH", "/api/v1/settings", owner, `{"announce_channel":"12345"}`)
	do(200, "PATCH", "/api/v1/settings", owner, `{"telegram_token":"123456:test-token-abc","announce_channel":"@my_channel"}`)
	do(403, "POST", at, plain, `{"text":"hello"}`)
	do(403, "GET", at, agent, "") // a key may post, not read what was posted
	do(422, "POST", at, agent, `{"text":"  "}`)
	do(422, "POST", at, agent, `{"text":"`+strings.Repeat("a", announceLength+1)+`"}`)

	fail = true
	do(502, "POST", at, agent, `{"text":"Sethu is out"}`)
	fail = false
	do(201, "POST", at, agent, `{"text":"Sethu is out"}`) // a failed try is not remembered
	do(409, "POST", at, agent, `{"text":"Sethu is out"}`)
	if len(sent) != 1 || !strings.Contains(sent[0], `"chat_id":"@my_channel"`) || !strings.Contains(sent[0], "Sethu is out") {
		t.Fatalf("sent: %v", sent)
	}
	if list := do(200, "GET", at, owner, ""); !strings.Contains(list, `"by":"tools / agent"`) {
		t.Fatalf("list: %s", list)
	}
	for i := 1; i < announcePerDay; i++ {
		do(201, "POST", at, owner, `{"text":"post `+strings.Repeat("x", i)+`"}`)
	}
	do(429, "POST", at, owner, `{"text":"one too many"}`)
	// Only the last post's words are kept, and the first is still not repeated.
	list := do(200, "GET", at, owner, "")
	if strings.Contains(list, "Sethu is out") || strings.Count(list, `"text"`) != 1 {
		t.Fatalf("kept: %s", list)
	}
	do(409, "POST", at, owner, `{"text":"Sethu is out"}`)
}

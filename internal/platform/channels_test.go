package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/auth"
)

// A private channel has no @name: the bot's own updates give its number.
func TestFindChannel(t *testing.T) {
	p, _ := testPlatform(t)
	bot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"result":[
			{"update_id":1,"message":{"chat":{"id":42,"type":"private"}}},
			{"update_id":2,"my_chat_member":{"chat":{"id":-1001111111111,"type":"channel","title":"News"}}},
			{"update_id":3,"channel_post":{"chat":{"id":-1001111111111,"type":"channel","title":"News"}}},
			{"update_id":4,"channel_post":{"chat":{"id":-1002222222222,"type":"channel","title":"Other"}}}]}`))
	}))
	defer bot.Close()
	p.TelegramAPI = bot.URL
	owner, err := auth.RotateOwner(p.Store)
	if err != nil {
		t.Fatal(err)
	}
	h := p.Handler()
	call(h, "PATCH", "/api/v1/settings", owner, `{"telegram_token":"123456:test-token-abc"}`)
	rec := call(h, "POST", "/api/v1/telegram/channels", owner, "")
	got := rec.Body.String()
	if rec.Code != 200 || strings.Count(got, "-1001111111111") != 1 || !strings.Contains(got, `"name":"Other"`) || strings.Contains(got, `"42"`) {
		t.Fatalf("channels: %d %s", rec.Code, got)
	}
}

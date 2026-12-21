package platform

import (
	"context"
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/store"
)

func TestAWebhookOrJobWithItsOwnChat(t *testing.T) {
	p, b, as := withBot(t)
	p.Cfg.MaxAttempts = 1
	const base = "/api/v1/projects/tools"
	as(422, "POST", base+"/jobs", `{"id":"j1","schedule":"0 9 * * *","handler":"telegram","chat":"nowhere"}`)
	as(200, "PATCH", base, `{"telegram_chat":"-100111"}`)
	as(201, "POST", base+"/jobs", `{"id":"j1","schedule":"0 9 * * *","handler":"telegram","chat":"-100222:5"}`)
	as(201, "POST", base+"/jobs", `{"id":"j2","schedule":"0 9 * * *","handler":"telegram"}`)
	as(201, "POST", base+"/webhooks", `{"name":"releases","handler":"http_callback","callback_url":"http://127.0.0.1:1/x","verify":"signature","chat":"-100333"}`)
	for _, source := range [][2]string{{"cron", "j1"}, {"cron", "j2"}, {"webhook", "releases"}} {
		ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: source[0], Source: source[1]})
		if err != nil {
			t.Fatal(err)
		}
		p.handle(context.Background(), ev)
		p.alerts.sending.Wait()
	}
	// Its own chat, else the project's; failures go the same way.
	if got := strings.Join(b.chats, " "); got != "-100222:5 -100111 -100333" {
		t.Fatalf("chats: %s", got)
	}
}

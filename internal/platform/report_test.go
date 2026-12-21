package platform

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

func TestStatusReport(t *testing.T) {
	p, b, as := withBot(t)
	p.Cfg.MaxAttempts = 1
	define(t, p, config.Endpoint{Name: "bad", Project: "tools", AllowUnsigned: true, Handler: "http_callback", CallbackURL: "http://127.0.0.1:1/x"})
	define(t, p, config.Endpoint{Name: "good", Project: "tools", AllowUnsigned: true, Handler: "log"})
	run := func(source string) {
		ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "webhook", Source: source, Payload: "{}"})
		if err != nil {
			t.Fatal(err)
		}
		p.handle(context.Background(), ev)
		p.alerts.sending.Wait()
	}
	for _, s := range []string{"good", "good", "bad"} {
		run(s)
	}
	// The totals outlive the events themselves.
	if err := p.Store.TrimEvents("tools", 0, 0); err != nil {
		t.Fatal(err)
	}
	as(422, "POST", "/api/v1/projects/tools/jobs", `{"id":"x","schedule":"0 9 * * *","handler":"report","period":"year"}`)
	as(422, "POST", "/api/v1/projects/tools/webhooks", `{"name":"x1","handler":"report","verify":"signature"}`)
	as(201, "POST", "/api/v1/projects/tools/jobs", `{"id":"status","schedule":"0 9 * * *","handler":"report","period":"week","message":"Weekly"}`)
	id := as(202, "POST", "/api/v1/jobs/status/run", "")["id"].(string)
	ev, _ := p.Store.EventByID(id)
	b.messages = nil
	p.handle(context.Background(), ev)
	got := as(200, "GET", "/api/v1/events/"+id, "")
	text := got["output"].(string)
	for _, want := range []string{"Weekly", "Server status", "Last 7 days:", "Events: 2 ran, 1 failed", "tools / bad failed 1 times", "Disk:", "Traffic:"} {
		if !strings.Contains(text, want) {
			t.Fatalf("report lacks %q:\n%s", want, text)
		}
	}
	if len(b.messages) != 1 || !strings.HasPrefix(b.messages[0], "#tools #report\n") {
		t.Fatalf("sent: %q", b.messages)
	}
	// Without Telegram the report is still made, and says it was not sent.
	as(200, "PATCH", "/api/v1/settings", `{"telegram_token":""}`)
	ev, _, _ = p.Store.AppendEvent(store.Event{Project: "tools", Type: "manual", Source: "status"})
	p.handle(context.Background(), ev)
	if got := as(200, "GET", "/api/v1/events/"+ev.ID, ""); got["status"] != "done" || !strings.Contains(got["output"].(string), "not sent") {
		t.Fatalf("without telegram: %v", got)
	}
	if err := p.Store.ForgetDays(time.Now().AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if totals, _ := p.Store.Since(time.Now().AddDate(0, 0, -30)); totals.Done+totals.Failed != 0 {
		t.Fatalf("old days kept: %+v", totals)
	}
}

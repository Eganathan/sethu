package platform

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/store"
)

func TestCheckAPage(t *testing.T) {
	p, b, as := withBot(t)
	p.Cfg.MaxAttempts = 1
	status := 200
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte("<h1>Welcome home</h1>"))
	}))
	t.Cleanup(site.Close)
	const base = "/api/v1/projects/tools"
	as(422, "POST", base+"/webhooks", `{"name":"x1","handler":"check","verify":"signature"}`)
	as(422, "POST", base+"/jobs", `{"id":"up","schedule":"*/5 * * * *","handler":"check"}`)
	as(422, "POST", base+"/jobs", `{"id":"up","schedule":"*/5 * * * *","handler":"check","callback_url":"file:///etc/passwd"}`)
	as(201, "POST", base+"/jobs", `{"id":"up","schedule":"*/5 * * * *","handler":"check","callback_url":"`+site.URL+`/?k=hidden","expect":"Welcome","max_seconds":5}`)
	run := func() store.Event {
		ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "manual", Source: "up"})
		if err != nil {
			t.Fatal(err)
		}
		p.handle(context.Background(), ev)
		p.alerts.sending.Wait()
		got, _ := p.Store.EventByID(ev.ID)
		return got
	}
	if ev := run(); ev.Status != "done" || !strings.HasPrefix(ev.Output, "200 in ") {
		t.Fatalf("a good page: %+v", ev)
	}
	status = 503
	if ev := run(); ev.Status != "dead" || ev.LastError != "answered 503" {
		t.Fatalf("a broken page: %+v", ev)
	}
	status = 200
	run()
	run()
	if len(b.messages) != 2 || !strings.Contains(b.messages[0], "tools / up failed") || !strings.Contains(b.messages[1], "works again") {
		t.Fatalf("told once each way: %q", b.messages)
	}
	as(200, "PATCH", base+"/jobs/up", `{"expect":"Goodbye"}`)
	if ev := run(); ev.Status != "dead" || !strings.Contains(ev.LastError, "does not contain") {
		t.Fatalf("missing text: %+v", ev)
	}
	site.Close()
	if ev := run(); !strings.Contains(ev.LastError, "could not be reached") || strings.Contains(ev.LastError, "hidden") {
		t.Fatalf("a dead site: %+v", ev)
	}
}

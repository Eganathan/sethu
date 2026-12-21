package platform

import (
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

func TestPlaceholders(t *testing.T) {
	p, _, as := withBot(t)
	ev := store.Event{Project: "tools", Source: "github", Type: "webhook",
		Payload: `{"repository":{"name":"sethu"},"tags":["v1","v2"],"n":12,"draft":false}`}
	got := p.notice("{project}/{name}: {payload.repository.name} {payload.tags.1} {payload.n} {payload.draft} {payload.nope} {typo} {Not} {}", ev)
	if got != "tools/github: sethu v2 12 false - {typo} {Not} {}" {
		t.Fatalf("got %q", got)
	}
	if s := p.notice("{disk_free} | {uptime} | {events_failed} | {date} {time} {weekday}", ev); strings.Contains(s, "{") {
		t.Fatalf("server values left unfilled: %s", s)
	}
	// A written message is all that is sent; no message keeps the content.
	if s := p.notice("hello", ev); s != "hello" {
		t.Fatalf("%q", s)
	}
	if s := p.notice("", ev); !strings.Contains(s, "tools / github") || !strings.Contains(s, "sethu") {
		t.Fatalf("%q", s)
	}
	// Payload text is never read as more placeholders.
	if s := p.notice("{payload.a}", store.Event{Payload: `{"a":"{version} {payload.a}"}`}); s != "{version} {payload.a}" {
		t.Fatalf("filled twice: %q", s)
	}

	define(t, p, config.Endpoint{Name: "github", Project: "tools", Handler: "telegram", AllowUnsigned: true})
	if _, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "webhook", Source: "github", Payload: `{"action":"published"}`}); err != nil {
		t.Fatal(err)
	}
	got2 := as(200, "POST", "/api/v1/projects/tools/preview", `{"name":"github","message":"It was {payload.action} {oops}"}`)
	if got2["text"] != "It was published {oops}" || toJSON(got2["unknown"]) != `["oops"]` {
		t.Fatalf("preview from the last delivery: %v", got2)
	}
	sample := as(200, "POST", "/api/v1/projects/tools/preview", `{"name":"github","message":"{payload.action}","payload":"{\"action\":\"sample\"}"}`)
	if sample["text"] != "sample" {
		t.Fatalf("preview from a sample: %v", sample)
	}
	as(404, "POST", "/api/v1/projects/nope/preview", `{"message":"x"}`)
}

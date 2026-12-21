package platform

import (
	"context"
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/store"
)

func TestActOnlyWhenAFieldMatches(t *testing.T) {
	p, b, as := withBot(t)
	const base = "/api/v1/projects/tools/webhooks"
	as(201, "POST", base, `{"name":"releases","handler":"telegram","verify":"signature","message":"{payload.release.tag_name} is out","only_field":"action","only_value":"published"}`)
	deliver := func(payload string) store.Event {
		ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "webhook", Source: "releases", Payload: payload})
		if err != nil {
			t.Fatal(err)
		}
		p.handle(context.Background(), ev)
		got, _ := p.Store.EventByID(ev.ID)
		return got
	}
	for payload, why := range map[string]string{`{"action":"created"}`: "action is created", `{"zen":"ping"}`: "did not arrive", `not json`: "did not arrive"} {
		if ev := deliver(payload); ev.Status != "done" || !strings.Contains(ev.Output, why) {
			t.Fatalf("%s: %+v", payload, ev)
		}
	}
	if len(b.messages) != 0 {
		t.Fatalf("sent for a skipped delivery: %q", b.messages)
	}
	deliver(`{"action":"published","release":{"tag_name":"v1.2"}}`)
	if len(b.messages) != 1 || !strings.HasSuffix(b.messages[0], "v1.2 is out") {
		t.Fatalf("messages: %q", b.messages)
	}
	// With no value the field only has to be there.
	as(200, "PATCH", base+"/releases", `{"only_field":"release.tag_name","only_value":""}`)
	deliver(`{"release":{"tag_name":"v2"}}`)
	deliver(`{"release":{}}`)
	if len(b.messages) != 2 {
		t.Fatalf("presence condition: %q", b.messages)
	}
}

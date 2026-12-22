package platform

import (
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/store"
)

func TestPostTemplates(t *testing.T) {
	p, _ := testPlatform(t)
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
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	const at = "/api/v1/announce/templates"

	do(403, "GET", at, agent, "")
	do(422, "POST", at, owner, `{"name":"","text":"x"}`)
	do(204, "POST", at, owner, `{"name":"Release","text":"A new version is out."}`)
	do(204, "POST", at, owner, `{"name":"Release","text":"Version out."}`) // the same name replaces
	if list := do(200, "GET", at, owner, ""); strings.Count(list, `"name"`) != 1 || !strings.Contains(list, "Version out.") {
		t.Fatalf("list: %s", list)
	}
	for i := 1; i < templatesMost; i++ {
		do(204, "POST", at, owner, `{"name":"`+strings.Repeat("n", i)+`","text":"x"}`)
	}
	do(422, "POST", at, owner, `{"name":"one too many","text":"x"}`)
	do(204, "DELETE", at+"?name=Release", owner, "")
	do(404, "DELETE", at+"?name=Release", owner, "")
}

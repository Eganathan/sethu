package platform

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/auth"
)

// A Sethu key belongs to no project and reaches only what it was given.
func TestSethuKeys(t *testing.T) {
	p, plain := testPlatform(t)
	owner, err := auth.RotateOwner(p.Store)
	if err != nil {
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
	do(403, "POST", "/api/v1/keys", plain, `{"name":"x","scopes":["ai.use"]}`)
	for _, refused := range []string{`["data.read"]`, `["owner"]`, `[]`} {
		do(422, "POST", "/api/v1/keys", owner, `{"name":"agent","scopes":`+refused+`}`)
	}
	do(422, "POST", "/api/v1/keys", owner, `{"name":"owner-session","scopes":["ai.use"]}`)
	var made struct {
		Data struct {
			Key string `json:"key"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(do(201, "POST", "/api/v1/keys", owner, `{"name":"agent","scopes":["announce.send"]}`)), &made)
	key := made.Data.Key

	do(409, "POST", "/api/v1/announce", key, `{"text":"hi"}`) // allowed, not set up
	do(403, "POST", "/api/v1/ai", key, `{"prompt":"hi"}`)     // not given
	for _, path := range []string{"/api/v1/projects", "/api/v1/keys", "/api/v1/system", "/api/v1/projects/tools/store", "/api/v1/events", "/api/v1/announce"} {
		do(403, "GET", path, key, "")
	}

	list := do(200, "GET", "/api/v1/keys", owner, "")
	if !strings.Contains(list, `"name":"agent"`) || strings.Contains(list, `"name":"owner`) {
		t.Fatalf("list: %s", list)
	}
	// Only Sethu keys can be revoked here: never the owner's own.
	rows, err := p.Store.ListKeys("")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range rows {
		if k.Name == auth.OwnerName && k.RevokedAt == "" {
			do(404, "DELETE", "/api/v1/keys/"+k.ID, owner, "")
		}
		if k.Name == "agent" {
			do(204, "DELETE", "/api/v1/keys/"+k.ID, owner, "")
		}
	}
	do(401, "POST", "/api/v1/announce", key, `{"text":"hi"}`)
	do(200, "GET", "/api/v1/me", owner, "")
}

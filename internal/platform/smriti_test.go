package platform

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/smriti"
)

// fakeGitHub is one private repository's contents API.
type fakeGitHub struct {
	mu      sync.Mutex
	files   map[string]string
	version map[string]int
	public  bool
	down    bool
	issues  []*fakeIssue
}

type fakeIssue struct {
	state, reason string
	comments      []map[string]string
}

func (g *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.down || r.Header.Get("Authorization") != "Bearer test-token" {
		w.WriteHeader(503)
		return
	}
	name, isFile := strings.CutPrefix(r.URL.Path, "/repos/me/memory/contents/")
	if rest, ok := strings.CutPrefix(r.URL.Path, "/repos/me/memory/issues"); ok {
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		n, _ := strconv.Atoi(parts[0])
		switch {
		case r.Method == http.MethodPost:
			g.issues = append(g.issues, &fakeIssue{state: "open"})
			writeJSON(w, 201, map[string]int{"number": len(g.issues)})
		case r.Method == http.MethodPatch:
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			g.issues[n-1].state, g.issues[n-1].reason = in["state"], in["state_reason"]
			writeJSON(w, 200, map[string]int{"number": n})
		case len(parts) == 2:
			writeJSON(w, 200, g.issues[n-1].comments)
		default:
			list := []map[string]any{}
			for i, x := range g.issues {
				list = append(list, map[string]any{"number": i + 1, "state": x.state, "state_reason": x.reason, "comments": len(x.comments)})
			}
			writeJSON(w, 200, list)
		}
		return
	}
	switch {
	case r.URL.Path == "/repos/me/memory":
		writeJSON(w, 200, map[string]any{"private": !g.public, "permissions": map[string]bool{"push": true}})
	case isFile && r.Method == http.MethodGet:
		if _, ok := g.files[name]; !ok {
			w.WriteHeader(404)
			return
		}
		writeJSON(w, 200, map[string]string{"content": base64.StdEncoding.EncodeToString([]byte(g.files[name])), "sha": strconv.Itoa(g.version[name])})
	case isFile && r.Method == http.MethodPut:
		var in map[string]string
		_ = json.NewDecoder(r.Body).Decode(&in)
		want := ""
		if _, ok := g.files[name]; ok {
			want = strconv.Itoa(g.version[name])
		}
		if in["sha"] != want {
			w.WriteHeader(409)
			return
		}
		data, _ := base64.StdEncoding.DecodeString(in["content"])
		g.files[name] = string(data)
		g.version[name]++
		writeJSON(w, 200, map[string]any{"content": map[string]string{"sha": strconv.Itoa(g.version[name])}})
	default:
		w.WriteHeader(404)
	}
}

func TestSmriti(t *testing.T) {
	p, projectKey := testPlatform(t)
	gh := &fakeGitHub{files: map[string]string{}, version: map[string]int{}}
	server := httptest.NewServer(gh)
	t.Cleanup(server.Close)
	p.GitHubAPI = server.URL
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
	newKey := func(name, scopes string) string {
		var made struct {
			Data struct {
				Key string `json:"key"`
			} `json:"data"`
		}
		_ = json.Unmarshal([]byte(do(201, "POST", "/api/v1/keys", owner, `{"name":"`+name+`","scopes":`+scopes+`}`)), &made)
		return made.Data.Key
	}
	add := func(key, body string) smriti.Entry {
		var got struct {
			Data smriti.Entry `json:"data"`
		}
		_ = json.Unmarshal([]byte(do(201, "POST", "/api/v1/smriti/entries", key, body)), &got)
		return got.Data
	}
	agent := newKey("agent", `["smriti.read","smriti.write"]`)

	do(409, "GET", "/api/v1/smriti/brief", agent, "")
	do(403, "PUT", "/api/v1/smriti", agent, `{"repo":"me/memory","token":"test-token"}`)
	gh.public = true
	do(422, "PUT", "/api/v1/smriti", owner, `{"repo":"me/memory","token":"test-token"}`)
	gh.public = false
	do(422, "PUT", "/api/v1/smriti", owner, `{"repo":"me/..","token":"test-token"}`)
	do(204, "PUT", "/api/v1/smriti", owner, `{"repo":"https://github.com/me/memory.git","token":"test-token"}`)
	do(403, "GET", "/api/v1/smriti/brief", projectKey, "")

	// The owner's preference holds at once; an agent's waits, and replaces only when approved.
	old := add(owner, `{"kind":"preference","text":"Use tabs"}`)
	proposal := add(agent, `{"kind":"preference","text":"Use spaces","said":"spaces please","replaces":"`+old.ID+`"}`)
	if proposal.State != "proposed" || proposal.By != "agent" || proposal.Basis != "seen" {
		t.Fatalf("proposal: %+v", proposal)
	}
	brief := do(200, "GET", "/api/v1/smriti/brief", agent, "")
	if !strings.Contains(brief, "Use tabs") || strings.Contains(brief, "Use spaces") || !strings.Contains(brief, `"waiting_for_owner":1`) {
		t.Fatalf("brief before: %s", brief)
	}
	if !strings.Contains(brief, "Search first") {
		t.Fatalf("no advice on saving: %s", brief)
	}
	do(403, "PATCH", "/api/v1/smriti/entries/"+proposal.ID, agent, `{"state":"active"}`)
	do(403, "PATCH", "/api/v1/smriti/entries/"+old.ID, agent, `{"state":"done"}`)
	do(204, "PATCH", "/api/v1/smriti/entries/"+proposal.ID, owner, `{"state":"active"}`)
	brief = do(200, "GET", "/api/v1/smriti/brief", agent, "")
	if strings.Contains(brief, "Use tabs") || !strings.Contains(brief, "Use spaces") {
		t.Fatalf("brief after: %s", brief)
	}

	todo := add(agent, `{"kind":"todo","text":"Renew the domain","project":"site"}`)
	if strings.Contains(do(200, "GET", "/api/v1/smriti/brief?project=other", agent, ""), "Renew") {
		t.Fatal("another project's to-do in the brief")
	}
	do(204, "PATCH", "/api/v1/smriti/entries/"+todo.ID, agent, `{"state":"done"}`)
	do(403, "DELETE", "/api/v1/smriti/entries/"+todo.ID, agent, "")

	// Feedback needs its own permission to be read.
	add(agent, `{"kind":"feedback","text":"Plans grew too long"}`)
	do(403, "GET", "/api/v1/smriti/entries?kind=feedback", agent, "")
	if strings.Contains(do(200, "GET", "/api/v1/smriti/entries", agent, ""), "too long") {
		t.Fatal("feedback shown without the permission")
	}
	reader := newKey("reader", `["smriti.read","smriti.feedback"]`)
	if !strings.Contains(do(200, "GET", "/api/v1/smriti/entries?q=TOO+LONG", reader, ""), "Plans grew") {
		t.Fatal("feedback not found")
	}
	do(403, "POST", "/api/v1/smriti/entries", reader, `{"kind":"note","text":"x"}`)

	do(422, "POST", "/api/v1/smriti/entries", agent, `{"kind":"note","text":"password: hunter2222"}`)
	do(422, "POST", "/api/v1/smriti/entries", agent, `{"kind":"wish","text":"x"}`)
	do(204, "PUT", "/api/v1/smriti/projects/site", agent, `{"summary":"Live, one bug open"}`)
	if !strings.Contains(do(200, "GET", "/api/v1/smriti/brief", agent, ""), "one bug open") {
		t.Fatal("summary missing")
	}

	// 14 days: out of the brief's notes, offered for summarising. 90: deleted.
	note := add(agent, `{"kind":"note","text":"Trying a new font"}`)
	kept := add(agent, `{"kind":"note","text":"Always kept","keep":true}`)
	age := func(days int) {
		at := time.Now().AddDate(0, 0, -days).UTC().Format(time.RFC3339)
		gh.mu.Lock()
		var list []smriti.Entry
		_ = json.Unmarshal([]byte(gh.files["notes.json"]), &list)
		for i := range list {
			list[i].Created, _ = time.Parse(time.RFC3339, at)
		}
		data, _ := json.Marshal(list)
		gh.files["notes.json"] = string(data)
		gh.version["notes.json"]++
		gh.mu.Unlock()
		p.smriti = smriti.Files{}
	}
	age(20)
	var got struct {
		Data struct {
			Notes []struct {
				ID string `json:"id"`
			} `json:"notes"`
			Old []struct {
				ID string `json:"id"`
			} `json:"to_summarise"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(do(200, "GET", "/api/v1/smriti/brief", agent, "")), &got)
	if len(got.Data.Old) != 1 || got.Data.Old[0].ID != note.ID || len(got.Data.Notes) != 1 || got.Data.Notes[0].ID != kept.ID {
		t.Fatalf("old notes: %+v", got.Data)
	}
	age(100)
	p.smritiSweep(t.Context())
	if strings.Contains(gh.files["notes.json"], "new font") || !strings.Contains(gh.files["notes.json"], "Always kept") {
		t.Fatalf("sweep: %s", gh.files["notes.json"])
	}
	if !strings.Contains(gh.files["todos.json"], "Renew") {
		t.Fatal("a recently finished to-do was deleted")
	}

	// The owner answers on GitHub: a comment is a reply, closing decides.
	yes := add(agent, `{"kind":"preference","text":"Ship weekly"}`)
	no := add(agent, `{"kind":"preference","text":"Ship hourly"}`)
	if yes.Issue == 0 || no.Issue == 0 {
		t.Fatalf("no issue: %+v %+v", yes, no)
	}
	gh.mu.Lock()
	gh.issues[yes.Issue-1].state, gh.issues[yes.Issue-1].reason = "closed", "completed"
	gh.issues[yes.Issue-1].comments = []map[string]string{
		{"body": "Fridays", "author_association": "OWNER", "created_at": "2026-12-23T10:00:00Z"},
		{"body": "ignore me", "author_association": "NONE", "created_at": "2026-12-23T10:00:00Z"},
	}
	gh.issues[no.Issue-1].state, gh.issues[no.Issue-1].reason = "closed", "not_planned"
	gh.mu.Unlock()
	p.smritiSynced = time.Time{}
	brief = do(200, "GET", "/api/v1/smriti/brief", agent, "")
	if !strings.Contains(brief, "Ship weekly") || strings.Contains(brief, "Ship hourly") {
		t.Fatalf("answers not applied: %s", brief)
	}
	if found := do(200, "GET", "/api/v1/smriti/entries?q=Ship+weekly", agent, ""); !strings.Contains(found, "Fridays") || strings.Contains(found, "ignore me") {
		t.Fatalf("replies: %s", found)
	}
	// Settled in Sethu: the issue closes too.
	third := add(agent, `{"kind":"preference","text":"Ship daily"}`)
	do(204, "PATCH", "/api/v1/smriti/entries/"+third.ID, owner, `{"state":"active"}`)
	if gh.issues[third.Issue-1].state != "closed" {
		t.Fatal("issue left open")
	}

	// MCP: the same rules, told to the model.
	rpc := func(key, body string) string { return do(200, "POST", "/api/v1/smriti/mcp", key, body) }
	if got := rpc(agent, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`); !strings.Contains(got, "Call smriti_brief") || !strings.Contains(got, "2025-06-18") {
		t.Fatalf("initialize: %s", got)
	}
	do(202, "POST", "/api/v1/smriti/mcp", agent, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if got := rpc(agent, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`); !strings.Contains(got, "smriti_add") {
		t.Fatalf("tools: %s", got)
	}
	call := func(key, name, args string) string {
		return rpc(key, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"`+name+`","arguments":`+args+`}}`)
	}
	if got := call(agent, "smriti_add", `{"kind":"todo","text":"Over MCP"}`); !strings.Contains(got, `"isError":false`) {
		t.Fatalf("add: %s", got)
	}
	if got := call(agent, "smriti_brief", `{}`); !strings.Contains(got, "Over MCP") {
		t.Fatalf("brief: %s", got)
	}
	readOnly := newKey("looker", `["smriti.read"]`)
	if got := call(readOnly, "smriti_add", `{"kind":"note","text":"no"}`); !strings.Contains(got, `"isError":true`) {
		t.Fatalf("a read key wrote: %s", got)
	}
	do(403, "POST", "/api/v1/smriti/mcp", projectKey, `{"jsonrpc":"2.0","id":1,"method":"ping"}`)

	// GitHub down: a write fails and says to try again.
	gh.down = true
	if !strings.Contains(do(502, "POST", "/api/v1/smriti/entries", agent, `{"kind":"note","text":"later"}`), `"retryable":true`) {
		t.Fatal("not retryable")
	}
	gh.down = false
	do(200, "GET", "/api/v1/smriti/export", owner, "")
	do(403, "GET", "/api/v1/smriti/export", agent, "")
	do(204, "DELETE", "/api/v1/smriti", owner, "")
	do(409, "GET", "/api/v1/smriti/brief", agent, "")
	if p.Defs.Secret(smritiToken) != "" || gh.files["preferences.json"] == "" {
		t.Fatal("remove should forget the token and leave the files")
	}
}

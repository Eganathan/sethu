package platform

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/definitions"
	"github.com/Eganathan/sethu/internal/store"
)

// owner returns a handler and a way to call it as the owner, checking the status.
func owner(t *testing.T) (*Platform, string, func(want int, method, path, body string) map[string]any) {
	t.Helper()
	p, _ := testPlatform(t)
	key, err := auth.RotateOwner(p.Store)
	if err != nil {
		t.Fatal(err)
	}
	h := p.Handler()
	return p, key, func(want int, method, path, body string) map[string]any {
		t.Helper()
		rec := call(h, method, path, key, body)
		if rec.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		data, _ := out["data"].(map[string]any)
		return data
	}
}

func TestStore(t *testing.T) {
	p, _, as := owner(t)
	const base = "/api/v1/projects/tools/store"
	as(200, "PUT", base+"/sessions/user:1", `{"value":{"name":"a"},"ttl":600}`)
	got := as(200, "GET", base+"/sessions/user:1", "")
	if got["expires_at"] == nil || got["revision"].(float64) != 1 {
		t.Fatalf("item: %v", got)
	}
	got = as(200, "PUT", base+"/sessions/user:1", `{"value":[1,2]}`)
	if got["expires_at"] != nil || got["revision"].(float64) != 2 {
		t.Fatalf("overwrite: %v", got)
	}
	// An expired item is gone from every read at once, before any cleanup.
	if _, err := p.Store.PutItem("tools", "sessions", "old", `1`, time.Now().Unix()-1, p.Quota); err != nil {
		t.Fatal(err)
	}
	as(404, "GET", base+"/sessions/old", "")
	as(404, "DELETE", base+"/sessions/old", "")
	cols, _ := p.Store.Collections("tools")
	if len(cols) != 1 || cols[0].Items != 1 {
		t.Fatalf("collections count an expired item: %v", cols)
	}
	if n, err := p.Store.DeleteExpired(); err != nil || n != 1 {
		t.Fatalf("cleanup: %d %v", n, err)
	}
	for path, body := range map[string]string{
		"/Bad/k": `{"value":1}`, "/ok/bad%20key": `{"value":1}`, "/ok/k": `{"ttl":5}`, "/ok/j": `{"value":1,"ttl":-1}`,
	} {
		as(422, "PUT", base+path, body)
	}
	as(413, "PUT", base+"/ok/big", `{"value":"`+strings.Repeat("x", MaxPayloadBytes)+`"}`)
	p.Quota = 20
	as(413, "PUT", base+"/ok/full", `{"value":"`+strings.Repeat("x", 30)+`"}`)
	as(404, "PUT", "/api/v1/projects/nope/store/a/b", `{"value":1}`)
	as(204, "DELETE", base+"/sessions/user:1", "")
	as(404, "GET", base+"/sessions/user:1", "")
}

func TestStorePages(t *testing.T) {
	p, key, as := owner(t)
	const base = "/api/v1/projects/tools/store/list"
	for _, k := range []string{"a1", "a2", "a3", "b1"} {
		as(200, "PUT", base+"/"+k, `{"value":1}`)
	}
	h := p.Handler()
	var page struct {
		Data []itemView `json:"data"`
		Page pageInfo   `json:"page"`
	}
	_ = json.Unmarshal(call(h, "GET", base+"?prefix=a&page_size=2", key, "").Body.Bytes(), &page)
	if len(page.Data) != 2 || !page.Page.HasMore {
		t.Fatalf("first page: %+v", page)
	}
	rec := call(h, "GET", base+"?prefix=a&page_size=2&cursor="+page.Page.NextCursor, key, "")
	if !strings.Contains(rec.Body.String(), `"a3"`) || strings.Contains(rec.Body.String(), `"b1"`) {
		t.Fatalf("second page: %s", rec.Body)
	}
	as(204, "DELETE", base, "")
	as(404, "DELETE", base, "")
}

func TestProjectKeysAndTheStore(t *testing.T) {
	p, _, as := owner(t)
	as(201, "POST", "/api/v1/projects", `{"name":"other"}`)
	as(422, "POST", "/api/v1/projects/tools/keys", `{"name":"app","scopes":["owner"]}`)
	as(422, "POST", "/api/v1/projects/tools/keys", `{"name":"owner","scopes":["store.read"]}`)
	key := as(201, "POST", "/api/v1/projects/tools/keys", `{"name":"app","scopes":["store.read"]}`)["key"].(string)
	as(409, "POST", "/api/v1/projects/tools/keys", `{"name":"app","scopes":["store.read"]}`)
	h := p.Handler()
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/v1/projects/tools/store", 200},
		{"PUT", "/api/v1/projects/tools/store/a/b", 403}, // read only
		{"GET", "/api/v1/projects/other/store", 403},     // another project
		{"GET", "/api/v1/projects/tools/keys", 403},      // owner only
		{"GET", "/api/v1/system", 403},                   // owner only
		{"DELETE", "/api/v1/projects/tools?confirm=tools", 403},
	} {
		if rec := call(h, c.method, c.path, key, `{"value":1}`); rec.Code != c.want {
			t.Fatalf("%s %s: %d want %d", c.method, c.path, rec.Code, c.want)
		}
	}
	keys, _ := p.Store.ListKeys("tools")
	var id string
	for _, k := range keys {
		if k.Name == "app" {
			id = k.ID
		}
	}
	as(404, "DELETE", "/api/v1/projects/other/keys/"+id, "") // not other's key
	as(204, "DELETE", "/api/v1/projects/tools/keys/"+id, "")
	if rec := call(h, "GET", "/api/v1/projects/tools/store", key, ""); rec.Code != 401 {
		t.Fatalf("revoked key: %d", rec.Code)
	}
}

func TestWebhooksAndTheirSenders(t *testing.T) {
	p, _, as := owner(t)
	const base = "/api/v1/projects/tools/webhooks"
	as(409, "POST", base, `{"name":"github","handler":"log","verify":"signature"}`)
	as(422, "POST", base, `{"name":"x1","handler":"http_callback","verify":"signature"}`)
	as(422, "POST", base, `{"name":"x1","handler":"log","verify":"none"}`)
	h := p.Handler()
	deliver := func(path string, headers map[string]string) int {
		return post(h, path, `{"a":1}`, headers).Code
	}

	secret := as(201, "POST", base, `{"name":"tg","handler":"log","verify":"telegram"}`)["secret"].(string)
	if deliver("/hooks/tg", nil) != 401 || deliver("/hooks/tg", map[string]string{"X-Telegram-Bot-Api-Secret-Token": secret}) != 202 {
		t.Fatal("telegram header")
	}
	made := as(201, "POST", base, `{"name":"plain","handler":"log","verify":"address"}`)
	path := made["webhook"].(map[string]any)["path"].(string)
	if deliver("/hooks/plain", nil) != 401 || deliver("/hooks/plain/wrong", nil) != 401 || deliver(path, nil) != 202 {
		t.Fatal("secret address", path)
	}
	secret = as(201, "POST", base, `{"name":"gh2","handler":"log","verify":"signature"}`)["secret"].(string)
	sign := func(s string) map[string]string {
		mac := hmac.New(sha256.New, []byte(s))
		mac.Write([]byte(`{"a":1}`))
		return map[string]string{"X-Hub-Signature-256": "sha256=" + hex.EncodeToString(mac.Sum(nil))}
	}
	if deliver("/hooks/gh2", sign(secret)) != 202 {
		t.Fatal("signature")
	}
	fresh := as(201, "POST", base+"/gh2/secret", "")["secret"].(string)
	if deliver("/hooks/gh2", sign(secret)) != 401 || deliver("/hooks/gh2", sign(fresh)) != 202 {
		t.Fatal("a replaced secret must stop working")
	}
	as(200, "PATCH", base+"/gh2", `{"handler":"http_callback","callback_url":"http://127.0.0.1:1/x"}`)
	as(404, "PATCH", "/api/v1/projects/other/webhooks/gh2", `{"handler":"log"}`)
	as(204, "DELETE", base+"/gh2", "")
	if deliver("/hooks/gh2", sign(fresh)) != 404 {
		t.Fatal("deleted webhook still answers")
	}
}

func TestJobs(t *testing.T) {
	p, _, as := owner(t)
	const base = "/api/v1/projects/tools/jobs"
	as(422, "POST", base, `{"id":"bad","schedule":"nope"}`)
	as(422, "POST", base, `{"id":"never","schedule":"0 0 30 2 *"}`)
	made := as(201, "POST", base, `{"id":"nightly","schedule":"30 2 * * *"}`)
	if made["next_run_at"] == nil || made["missed_run"] != "skip" {
		t.Fatalf("job: %v", made)
	}
	if paused := as(200, "PATCH", base+"/nightly", `{"paused":true}`); paused["next_run_at"] != nil {
		t.Fatalf("paused job has a next run: %v", paused)
	}
	if next := as(200, "POST", "/api/v1/cron/preview", `{"schedule":"0 9 * * 1"}`)["next"].([]any); len(next) != 3 {
		t.Fatalf("preview: %v", next)
	}
	select {
	case <-p.Defs.Changed():
	default:
		t.Fatal("the scheduler was not told of the change")
	}
	as(204, "DELETE", base+"/nightly", "")
	as(404, "DELETE", base+"/nightly", "")
}

func TestCronDaysLikeCron(t *testing.T) {
	from := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC) // a Monday
	for expr, want := range map[string]time.Time{
		"0 0 25 * 3":   time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), // Wednesday OR the 25th
		"0 0 * * 7":    time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), // 7 is Sunday
		"0 0 29 2 *":   time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC),
		"15 3 1 */2 *": time.Date(2027, 1, 1, 3, 15, 0, 0, time.UTC),
	} {
		c, err := ParseCron(expr)
		if err != nil {
			t.Fatal(expr, err)
		}
		if got := c.Next(from); !got.Equal(want) {
			t.Fatalf("%s: %v want %v", expr, got, want)
		}
	}
}

func TestDeleteProjectTakesEverythingAndStaysGone(t *testing.T) {
	p, _, as := owner(t)
	as(200, "PUT", "/api/v1/projects/tools/store/a/b", `{"value":1}`)
	as(201, "POST", "/api/v1/projects/tools/keys", `{"name":"app","scopes":["store.read"]}`)
	as(202, "POST", "/api/v1/jobs/daily-check/run", "")
	as(422, "DELETE", "/api/v1/projects/tools", "")
	as(204, "DELETE", "/api/v1/projects/tools?confirm=tools", "")
	if _, ok := p.Projects.Get("tools"); ok {
		t.Fatal("still listed")
	}
	counts, _ := p.Store.Counts("tools")
	cols, _ := p.Store.Collections("tools")
	keys, _ := p.Store.ListKeys("tools")
	if counts["pending"]+counts["done"] != 0 || len(cols) != 0 || len(keys) != 0 {
		t.Fatalf("left behind: %v %v %v", counts, cols, keys)
	}
	// A restart reads the saved definitions, not the config, so nothing returns.
	again, err := definitions.Open(filepath.Dir(p.Cfg.DBPath), config.Config{Jobs: []config.Job{{ID: "daily-check", Project: "tools"}}})
	if err != nil || len(again.Jobs())+len(again.Webhooks()) != 0 {
		t.Fatalf("came back: %v %v", again.Jobs(), err)
	}
}

func TestEventsAndRetention(t *testing.T) {
	p, _, as := owner(t)
	ev, _, _ := p.Store.AppendEvent(store.Event{Project: "tools", Type: "manual", Source: "x"})
	as(404, "DELETE", "/api/v1/events/"+ev.ID, "") // still waiting
	_ = p.Store.Complete(ev.ID)
	if n, _ := p.Store.PurgeEvents(time.Now().AddDate(0, 0, -30)); n != 0 {
		t.Fatal("a new event was purged")
	}
	as(204, "DELETE", "/api/v1/events/"+ev.ID, "")
	as(422, "PATCH", "/api/v1/settings", `{"event_days":-1}`)
	as(200, "PATCH", "/api/v1/settings", `{"event_days":0}`)
	if p.Defs.Settings().EventDays != 0 {
		t.Fatal("setting not saved")
	}
}

func TestKeyFileCanBeRemoved(t *testing.T) {
	p, _, as := owner(t)
	path := filepath.Join(filepath.Dir(p.Cfg.DBPath), OwnerKeyFile)
	if err := os.WriteFile(path, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	if as(200, "GET", "/api/v1/system", "")["key_file"] != true {
		t.Fatal("the file is not reported")
	}
	as(204, "DELETE", "/api/v1/owner/key-file", "")
	as(204, "DELETE", "/api/v1/owner/key-file", "")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("still there")
	}
}

func TestSystemAndHealth(t *testing.T) {
	p, _, as := owner(t)
	as(200, "GET", "/api/v1/projects", "")
	got := as(200, "GET", "/api/v1/system", "")
	for _, field := range []string{"memory", "disk", "database", "events", "usage", "uptime_seconds"} {
		if got[field] == nil {
			t.Fatalf("system is missing %s: %v", field, got)
		}
	}
	if got["memory"].(map[string]any)["in_use_bytes"].(float64) <= 0 || len(got["usage"].([]any)) != 1 {
		t.Fatalf("memory or usage: %v", got)
	}
	h := p.Handler()
	p.Store.Close()
	if rec := call(h, "GET", "/healthz", "", ""); rec.Code != 503 {
		t.Fatalf("health with no database: %d", rec.Code)
	}
}

func TestBackupRestores(t *testing.T) {
	p, key, as := owner(t)
	as(200, "PUT", "/api/v1/projects/tools/store/a/kept", `{"value":"yes"}`)
	secret := as(201, "POST", "/api/v1/projects/tools/webhooks", `{"name":"tg","handler":"log","verify":"telegram"}`)["secret"].(string)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/backup", nil)
	req.Header.Set("X-API-Key", key)
	rec := httptest.NewRecorder()
	p.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("backup: %d", rec.Code)
	}
	dir := t.TempDir()
	zip, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	for archive := tar.NewReader(zip); ; {
		head, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(archive)
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(head.Name)), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.Open(filepath.Join(dir, filepath.Base(p.Cfg.DBPath)))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if it, err := st.GetItem("tools", "a", "kept"); err != nil || it.Value != `"yes"` {
		t.Fatalf("item not restored: %v %v", it, err)
	}
	if _, err := st.KeyByHash(auth.HashKey(key)); err != nil {
		t.Fatal("owner key not restored")
	}
	defs, err := definitions.Open(dir, config.Config{})
	if err != nil || defs.Secret("tg") != secret {
		t.Fatalf("definitions not restored: %v", err)
	}
}

func TestCleanupKeepsTheDatabaseSmall(t *testing.T) {
	p, _, _ := owner(t)
	add := func(n int, payload string) {
		for range n {
			ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "manual", Source: "x", Payload: payload})
			if err != nil {
				t.Fatal(err)
			}
			if err := p.Store.Complete(ev.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	finished := func() int {
		c, _ := p.Store.Counts("tools")
		return c["done"]
	}
	add(5, "small")
	waiting, _, _ := p.Store.AppendEvent(store.Event{Project: "tools", Type: "manual", Source: "x"})
	if err := p.Store.TrimEvents("tools", 3, 1<<20); err != nil || finished() != 3 {
		t.Fatalf("by count: %d %v", finished(), err)
	}
	if err := p.Store.TrimEvents("tools", 100, 11); err != nil || finished() != 2 { // two payloads of 5 bytes fit in 11
		t.Fatalf("by size: %d %v", finished(), err)
	}
	if _, err := p.Store.EventByID(waiting.ID); err != nil {
		t.Fatal("a waiting event was trimmed")
	}
	add(60, strings.Repeat("x", 100<<10))
	size := func() int64 { z, _ := p.Store.Size(); return z.DatabaseBytes }
	full := size()
	if err := p.Store.TrimEvents("tools", 1, 1<<20); err != nil {
		t.Fatal(err)
	}
	if size() < full {
		t.Fatal("deleting alone should not shrink the file")
	}
	if err := p.Store.Compact(); err != nil {
		t.Fatal(err)
	}
	if after := size(); after > full/10 {
		t.Fatalf("compact: %d of %d bytes left", after, full)
	}
}

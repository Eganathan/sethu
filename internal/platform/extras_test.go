package platform

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Eganathan/sethu/internal/backup"
	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

const token = "123456:abcdefghijklmnopqrstuvwxyz"

// bot stands in for Telegram.
type bot struct {
	mu       sync.Mutex
	messages []string
	chats    []string // chat_id, with :topic when given
	file     []byte
	refuse   bool
	webhook  map[string]any
	updates  string
}

func (b *bot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.refuse:
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"ok":false,"description":"chat not found"}`))
		return
	case r.URL.Path == "/bot"+token+"/sendMessage":
		var in struct {
			Text   string
			ChatID string `json:"chat_id"`
			Topic  int    `json:"message_thread_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		b.messages = append(b.messages, in.Text)
		if in.Topic > 0 {
			in.ChatID += ":" + strconv.Itoa(in.Topic)
		}
		b.chats = append(b.chats, in.ChatID)
	case r.URL.Path == "/bot"+token+"/setWebhook":
		b.webhook = map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&b.webhook)
	case r.URL.Path == "/bot"+token+"/deleteWebhook":
	case r.URL.Path == "/bot"+token+"/getUpdates":
		_, _ = w.Write([]byte(`{"ok":true,"result":` + b.updates + `}`))
		return
	case r.URL.Path == "/bot"+token+"/sendDocument":
		f, _, err := r.FormFile("document")
		if err == nil {
			b.file, _ = io.ReadAll(f)
		}
	default:
		w.WriteHeader(404)
		return
	}
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func withBot(t *testing.T) (*Platform, *bot, func(int, string, string, string) map[string]any) {
	t.Helper()
	p, _, as := owner(t)
	b := &bot{}
	server := httptest.NewServer(b)
	t.Cleanup(server.Close)
	p.TelegramAPI = server.URL
	as(200, "PATCH", "/api/v1/settings", `{"telegram_token":"`+token+`","telegram_chat":"-1001234"}`)
	return p, b, as
}

func TestTelegram(t *testing.T) {
	p, b, as := withBot(t)
	as(200, "POST", "/api/v1/telegram/test", "")
	// A webhook's arrival and a job's message are both passed on.
	define(t, p, config.Endpoint{Name: "github", Project: "tools", Handler: "telegram", Message: "New push {payload}", AllowUnsigned: true})
	as(201, "POST", "/api/v1/projects/tools/jobs", `{"id":"remind","schedule":"0 9 * * *","handler":"telegram","message":"Drink water"}`)
	for _, source := range []struct{ kind, name, payload string }{{"webhook", "github", `{"ref":"main"}`}, {"cron", "remind", `{}`}} {
		ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: source.kind, Source: source.name, Payload: source.payload})
		if err != nil {
			t.Fatal(err)
		}
		p.handle(context.Background(), ev)
	}
	if len(b.messages) != 3 || !strings.Contains(b.messages[1], "New push") || !strings.Contains(b.messages[1], `"ref": "main"`) || b.messages[2] != "#tools\nDrink water" {
		t.Fatalf("messages: %q", b.messages)
	}
	// The token is never read back, and never appears in an error.
	if s := as(200, "GET", "/api/v1/system", ""); s["telegram_token_set"] != true || strings.Contains(toJSON(s), token) {
		t.Fatal("token shown")
	}
	b.refuse = true
	as(502, "POST", "/api/v1/telegram/test", "")
	p.TelegramAPI = "http://127.0.0.1:1"
	err := p.sendMessage(context.Background(), "", "x")
	if err == nil || strings.Contains(err.Error(), token) {
		t.Fatalf("unreachable: %v", err)
	}
	as(422, "PATCH", "/api/v1/settings", `{"telegram_token":"../../x"}`)
	as(200, "PATCH", "/api/v1/settings", `{"telegram_token":""}`)
	if s := as(200, "GET", "/api/v1/system", ""); s["telegram_token_set"] != false {
		t.Fatal("token not removed")
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestScheduledBackup(t *testing.T) {
	p, b, as := withBot(t)
	// Without a passphrase only a reminder leaves the server.
	if got := as(200, "POST", "/api/v1/backup/send", ""); got["result"] != "reminder" || b.file != nil {
		t.Fatalf("no passphrase: %v", got)
	}
	as(422, "PATCH", "/api/v1/settings", `{"backup_passphrase":"short"}`)
	as(200, "PATCH", "/api/v1/settings", `{"backup_passphrase":"a long enough phrase","backup_every":"weekly"}`)
	p.scheduledBackup(context.Background())
	if len(b.file) == 0 || bytes.Contains(b.file, []byte(token)) || bytes.HasPrefix(b.file, []byte{0x1f, 0x8b}) {
		t.Fatal("no encrypted file was sent")
	}
	if _, err := backup.Decrypt(b.file, "the wrong phrase"); err == nil {
		t.Fatal("opened with the wrong passphrase")
	}
	plain, err := backup.Decrypt(b.file, "a long enough phrase")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gzip.NewReader(bytes.NewReader(plain)); err != nil {
		t.Fatal(err)
	}
	b.file = nil
	p.scheduledBackup(context.Background())
	if b.file != nil {
		t.Fatal("sent twice in a week")
	}
	now := time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		every string
		last  time.Time
		due   bool
	}{
		{"weekly", now.AddDate(0, 0, -7), true}, {"weekly", now.AddDate(0, 0, -6), false},
		{"monthly", now.AddDate(0, -1, 0), true}, {"monthly", now.AddDate(0, 0, -5), false},
		{"", time.Time{}, false}, {"monthly", time.Time{}, true},
	} {
		if backupDue(c.every, c.last, now) != c.due {
			t.Fatalf("%q since %v: want %v", c.every, c.last, c.due)
		}
	}
}

func TestBlockedAndPerKeyAddresses(t *testing.T) {
	p, key, as := owner(t)
	h := p.Handler()
	from := func(remote, forwarded, apiKey string) int {
		req := httptest.NewRequest("GET", "/api/v1/projects/tools/store", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-API-Key", apiKey)
		if forwarded != "" {
			req.Header.Set("X-Forwarded-For", forwarded)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	as(422, "PATCH", "/api/v1/settings", `{"blocked":["not-an-ip"]}`)
	as(422, "PATCH", "/api/v1/settings", `{"blocked":["192.0.2.0/24"]}`) // the test's own address
	as(200, "PATCH", "/api/v1/settings", `{"blocked":["203.0.113.0/24"]}`)
	if from("203.0.113.9:5", "", key) != 403 || from("198.51.100.1:5", "", key) != 200 {
		t.Fatal("block list")
	}
	// Unless the proxy is trusted, X-Forwarded-For is only the caller's word.
	if from("198.51.100.1:5", "203.0.113.9", key) != 200 {
		t.Fatal("an untrusted header was believed")
	}
	as(200, "PATCH", "/api/v1/settings", `{"trust_proxy":true}`)
	if from("198.51.100.1:5", "203.0.113.9", key) != 403 {
		t.Fatal("the proxy's address was not used")
	}
	// What the caller typed comes first; what the proxy saw comes last.
	if from("198.51.100.1:5", "1.1.1.1, 203.0.113.9", key) != 403 || from("198.51.100.1:5", "203.0.113.9, 1.1.1.1", key) != 200 {
		t.Fatal("the wrong entry was used")
	}
	pinned := as(201, "POST", "/api/v1/projects/tools/keys", `{"name":"server","scopes":["store.read"],"addresses":["198.51.100.7"]}`)["key"].(string)
	if from("10.0.0.1:5", "198.51.100.7", pinned) != 200 || from("10.0.0.1:5", "198.51.100.8", pinned) != 401 {
		t.Fatal("per-key address")
	}
	as(422, "POST", "/api/v1/projects/tools/keys", `{"name":"bad","scopes":["store.read"],"addresses":["x"]}`)
}

func TestCompression(t *testing.T) {
	p, key, _ := owner(t)
	h := p.Handler()
	req := httptest.NewRequest("GET", "/api/v1/projects/tools/docs", nil)
	req.Header.Set("X-API-Key", key)
	plain := httptest.NewRecorder()
	h.ServeHTTP(plain, req)
	req.Header.Set("Accept-Encoding", "gzip")
	small := httptest.NewRecorder()
	h.ServeHTTP(small, req)
	if small.Header().Get("Content-Encoding") != "gzip" || small.Body.Len() >= plain.Body.Len()/2 {
		t.Fatalf("%d bytes, %d uncompressed", small.Body.Len(), plain.Body.Len())
	}
	zip, err := gzip.NewReader(small.Body)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(zip); !bytes.Equal(b, plain.Body.Bytes()) {
		t.Fatal("the content changed")
	}
}

func TestFailuresAreReported(t *testing.T) {
	p, b, as := withBot(t)
	p.Cfg.MaxAttempts = 1
	define(t, p, config.Endpoint{Name: "bad", Project: "tools", AllowUnsigned: true, Handler: "http_callback",
		CallbackURL: "http://127.0.0.1:1/hook?token=very-secret"})
	fail := func() {
		t.Helper()
		ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "webhook", Source: "bad", Payload: `{"card":"private"}`})
		if err != nil {
			t.Fatal(err)
		}
		p.handle(context.Background(), ev)
		p.alerts.sending.Wait()
	}
	fail()
	fail()
	fail()
	if len(b.messages) != 1 || !strings.Contains(b.messages[0], "tools / bad failed") {
		t.Fatalf("one message an hour: %q", b.messages)
	}
	if strings.Contains(b.messages[0], "very-secret") || strings.Contains(b.messages[0], "private") {
		t.Fatalf("the message carries what it should not: %s", b.messages[0])
	}
	p.alerts.sent["tools / bad"] = time.Now().Add(-2 * alertEvery)
	fail()
	if len(b.messages) != 2 || !strings.Contains(b.messages[1], "2 more") {
		t.Fatalf("after an hour: %q", b.messages)
	}
	as(200, "PATCH", "/api/v1/settings", `{"alerts_off":true}`)
	p.alerts.sent["tools / bad"] = time.Time{}
	fail()
	if len(b.messages) != 2 {
		t.Fatal("sent with alerts off")
	}
}

func TestEachProjectCanHaveItsOwnChat(t *testing.T) {
	p, b, as := withBot(t)
	as(201, "POST", "/api/v1/projects", `{"name":"my-blog"}`)
	as(422, "PATCH", "/api/v1/projects/my-blog", `{"telegram_chat":"not a chat"}`)
	as(200, "PATCH", "/api/v1/projects/my-blog", `{"description":"words"}`)
	as(200, "PATCH", "/api/v1/projects/my-blog", `{"telegram_chat":"-100555:45"}`)
	if prj, _ := p.Projects.Get("my-blog"); prj.Description != "words" || prj.TelegramChat != "-100555:45" {
		t.Fatalf("a change to one field lost the other: %+v", prj)
	}
	as(200, "POST", "/api/v1/projects/my-blog/telegram/test", "")
	as(200, "POST", "/api/v1/projects/tools/telegram/test", "")
	p.alert("my-blog", "publish", "boom")
	p.alerts.sending.Wait()
	as(404, "POST", "/api/v1/projects/nope/telegram/test", "")
	want := []string{"-100555:45", "-1001234", "-100555:45"}
	if strings.Join(b.chats, " ") != strings.Join(want, " ") {
		t.Fatalf("chats: %v", b.chats)
	}
	if !strings.HasPrefix(b.messages[0], "#my_blog\n") || !strings.HasPrefix(b.messages[2], "#my_blog #failure\n") {
		t.Fatalf("labels: %q", b.messages)
	}
}

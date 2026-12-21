package platform

import (
	"strconv"
	"strings"
	"testing"
)

func TestTelegramCommands(t *testing.T) {
	p, b, as := withBot(t)
	h := p.Handler()
	as(422, "POST", "/api/v1/telegram/commands", `{"url":"http://example.com","user_id":"42"}`)
	as(422, "POST", "/api/v1/telegram/commands", `{"url":"https://example.com","user_id":"me"}`)
	as(200, "POST", "/api/v1/telegram/commands", `{"url":"https://example.com/","user_id":"42"}`)
	if b.webhook["url"] != "https://example.com/telegram/commands" || b.webhook["secret_token"] == "" {
		t.Fatalf("webhook: %v", b.webhook)
	}
	secret := b.webhook["secret_token"].(string)
	as(201, "POST", "/api/v1/projects/tools/jobs", `{"id":"hello","schedule":"0 9 * * *","handler":"log"}`)
	update := 0
	send := func(secret string, from int, text string) int {
		update++
		rec := post(h, "/telegram/commands", `{"update_id":`+strconv.Itoa(update)+`,"message":{"text":"`+text+`","from":{"id":`+strconv.Itoa(from)+`},"chat":{"id":-100777},"message_thread_id":9}}`,
			map[string]string{"X-Telegram-Bot-Api-Secret-Token": secret})
		p.alerts.sending.Wait()
		return rec.Code
	}
	if send("wrong", 42, "/status") != 401 || send("", 42, "/status") != 401 {
		t.Fatal("unproven command accepted")
	}
	// A stranger, and ordinary chatter, get no answer at all.
	b.messages, b.chats = nil, nil
	send(secret, 7, "/status")
	send(secret, 42, "hello there")
	if len(b.messages) != 0 {
		t.Fatalf("answered: %q", b.messages)
	}
	ask := func(text string) string {
		b.messages, b.chats = nil, nil
		if send(secret, 42, text) != 200 || len(b.messages) != 1 || b.chats[0] != "-100777:9" {
			t.Fatalf("%s: %q to %v", text, b.messages, b.chats)
		}
		return b.messages[0]
	}
	for command, want := range map[string]string{
		"/status@my_bot": "Server status", "/failures": "Nothing has failed", "/help": "/pause",
		"/rm -rf /": "I don't know", "/run tools": "Use /run", "/pause other hello": "No job",
		"/pause tools hello": "is paused", "/resume tools hello": "running again",
	} {
		if got := ask(command); !strings.Contains(got, want) {
			t.Fatalf("%s: %q", command, got)
		}
	}
	// The same update again is not carried out twice.
	b.messages = nil
	update--
	send(secret, 42, "/status")
	if len(b.messages) != 0 {
		t.Fatal("a repeated update was answered")
	}
	b.updates = `[{"update_id":1,"message":{"from":{"id":42,"first_name":"Ada"},"chat":{"id":1}}}]`
	if got := as(200, "GET", "/api/v1/system", ""); got["commands_on"] != true {
		t.Fatal("not reported on")
	}
	as(204, "DELETE", "/api/v1/telegram/commands", "")
	if send(secret, 42, "/status") != 401 {
		t.Fatal("still answering after being turned off")
	}
}

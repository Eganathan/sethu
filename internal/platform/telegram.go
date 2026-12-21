package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Eganathan/sethu/internal/store"
)

// The bot token is kept with the other secrets, under a name no webhook can have.
const telegramToken = "telegram:token"

// telegramLimit is the largest file a bot may send.
const telegramLimit = 49 << 20

var errNoTelegram = errors.New("Telegram is not set up: add the bot token and chat in Settings")

// telegramCall posts to the bot API. The token is part of the address, so no
// error from here may carry the address.
func (p *Platform) telegramCall(ctx context.Context, method, contentType string, body io.Reader) error {
	token := p.Defs.Secret(telegramToken)
	if token == "" {
		return errNoTelegram
	}
	base := p.TelegramAPI
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/bot"+token+"/"+method, body)
	if err != nil {
		return errors.New("telegram: the token is not usable in an address")
	}
	req.Header.Set("Content-Type", contentType)
	client := *p.Client
	if method == "sendDocument" {
		client.Timeout = 5 * time.Minute // a file takes longer than a message
	}
	resp, err := client.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("telegram could not be reached: %s", strings.ReplaceAll(err.Error(), token, "***"))
	}
	defer resp.Body.Close()
	var answer struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&answer)
	if resp.StatusCode != 200 || !answer.OK {
		return fmt.Errorf("telegram refused (%d): %s", resp.StatusCode, answer.Description)
	}
	return nil
}

// chatFor is where a project's messages go: its own chat or topic, or else
// the server's.
func (p *Platform) chatFor(project string) string {
	if prj, ok := p.Projects.Get(project); ok && prj.TelegramChat != "" {
		return prj.TelegramChat
	}
	return p.Defs.Settings().TelegramChat
}

// destination splits "chat" or "chat:topic".
func destination(chat string) (id string, topic int) {
	id, rest, _ := strings.Cut(chat, ":")
	topic, _ = strconv.Atoi(rest)
	return id, topic
}

var notInTag = regexp.MustCompile(`[^A-Za-z0-9_]`)

// labels is the first line of every message, such as "#blog #failure", so one
// chat can be searched by project or kind.
func labels(project string, kinds ...string) string {
	if project == "" {
		project = "server"
	}
	out := []string{}
	for _, l := range append([]string{project}, kinds...) {
		out = append(out, "#"+notInTag.ReplaceAllString(l, "_"))
	}
	return strings.Join(out, " ")
}

// sendMessage labels a message and sends it to the project's chat; project ""
// is the server itself.
func (p *Platform) sendMessage(ctx context.Context, project, text string, kinds ...string) error {
	chat, topic := destination(p.chatFor(project))
	if chat == "" {
		return errNoTelegram
	}
	message := map[string]any{"chat_id": chat, "text": labels(project, kinds...) + "\n" + clip(text, 3500),
		"disable_web_page_preview": true}
	if topic > 0 {
		message["message_thread_id"] = topic
	}
	body, _ := json.Marshal(message)
	return p.telegramCall(ctx, "sendMessage", "application/json", bytes.NewReader(body))
}

func (p *Platform) sendFile(ctx context.Context, path, name, caption string) error {
	chat, topic := destination(p.Defs.Settings().TelegramChat)
	if chat == "" {
		return errNoTelegram
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("chat_id", chat)
	if topic > 0 {
		_ = form.WriteField("message_thread_id", strconv.Itoa(topic))
	}
	_ = form.WriteField("caption", labels("", "backup")+"\n"+caption)
	part, err := form.CreateFormFile("document", name)
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, f); err != nil {
		return err
	}
	if err := form.Close(); err != nil {
		return err
	}
	return p.telegramCall(ctx, "sendDocument", form.FormDataContentType(), &body)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// notice is the message for an event: the text declared on the webhook or job,
// with what arrived under it for a webhook.
func notice(message string, ev store.Event) string {
	head := message
	if head == "" {
		head = ev.Project + " / " + ev.Source
	}
	if ev.Type != "webhook" || ev.Payload == "" {
		return head
	}
	var pretty bytes.Buffer
	body := ev.Payload
	if json.Indent(&pretty, []byte(body), "", "  ") == nil {
		body = pretty.String()
	}
	return head + "\n\n" + body
}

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
)

// The bot token is kept with the other secrets, under a name no webhook can have.
const telegramToken = "telegram:token"

// telegramLimit is the largest file a bot may send.
const telegramLimit = 49 << 20

var errNoTelegram = errors.New("Telegram is not set up: add the bot token and chat under Connections")

// telegramResult posts to the bot API and returns its result. The token is
// part of the address, so no error from here may carry the address.
func (p *Platform) telegramResult(ctx context.Context, method, contentType string, body io.Reader) (json.RawMessage, error) {
	token := p.Defs.Secret(telegramToken)
	if token == "" {
		return nil, errNoTelegram
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TelegramAPI+"/bot"+token+"/"+method, body)
	if err != nil {
		return nil, errors.New("telegram: the token is not usable in an address")
	}
	req.Header.Set("Content-Type", contentType)
	if s, ok := body.(sized); ok {
		req.ContentLength = s.length
	}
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
		return nil, fmt.Errorf("telegram could not be reached: %s", strings.ReplaceAll(err.Error(), token, "***"))
	}
	defer resp.Body.Close()
	var answer struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, MaxPayloadBytes)).Decode(&answer)
	if resp.StatusCode != 200 || !answer.OK {
		return nil, fmt.Errorf("telegram refused (%d): %s", resp.StatusCode, answer.Description)
	}
	return answer.Result, nil
}

func (p *Platform) telegramCall(ctx context.Context, method, contentType string, body io.Reader) error {
	_, err := p.telegramResult(ctx, method, contentType, body)
	return err
}

// chatFor is where a project's messages go: its own chat or topic, or else
// the server's.
func (p *Platform) chatFor(project string) string {
	if prj, ok := p.Projects.Get(project); ok && prj.TelegramChat != "" {
		return prj.TelegramChat
	}
	return p.Defs.Settings().TelegramChat
}

// chatOf is where messages about one webhook or job go: its own chat, else
// the project's, else the server's.
func (p *Platform) chatOf(project, source string) string {
	if e, ok := p.Defs.Webhook(source); ok && e.Project == project && e.Chat != "" {
		return e.Chat
	}
	if j, ok := p.Defs.Job(source); ok && j.Project == project && j.Chat != "" {
		return j.Chat
	}
	return p.chatFor(project)
}

// sendAbout sends a labelled message about a webhook or job to its chat.
func (p *Platform) sendAbout(ctx context.Context, project, source, text string, kinds ...string) error {
	return p.sendTo(ctx, p.chatOf(project, source), labels(project, kinds...)+"\n"+text)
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
	return p.sendTo(ctx, p.chatFor(project), labels(project, kinds...)+"\n"+text)
}

// sendTo sends text to a chat, or a "chat:topic".
func (p *Platform) sendTo(ctx context.Context, to, text string) error {
	chat, topic := destination(to)
	if chat == "" {
		return errNoTelegram
	}
	message := map[string]any{"chat_id": chat, "text": clip(text, 3600), "disable_web_page_preview": true}
	if topic > 0 {
		message["message_thread_id"] = topic
	}
	body, _ := json.Marshal(message)
	return p.telegramCall(ctx, "sendMessage", "application/json", bytes.NewReader(body))
}

// sized is a streamed body that knows its length.
type sized struct {
	io.Reader
	length int64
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
	info, err := f.Stat()
	if err != nil {
		return err
	}
	// The parts around the file are built here; the file itself is streamed.
	var head bytes.Buffer
	form := multipart.NewWriter(&head)
	_ = form.WriteField("chat_id", chat)
	if topic > 0 {
		_ = form.WriteField("message_thread_id", strconv.Itoa(topic))
	}
	_ = form.WriteField("caption", labels("", "backup")+"\n"+caption)
	if _, err := form.CreateFormFile("document", name); err != nil {
		return err
	}
	tail := "\r\n--" + form.Boundary() + "--\r\n"
	body := sized{io.MultiReader(&head, f, strings.NewReader(tail)), int64(head.Len()) + info.Size() + int64(len(tail))}
	return p.telegramCall(ctx, "sendDocument", form.FormDataContentType(), body)
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

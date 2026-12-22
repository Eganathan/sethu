package platform

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	neturl "net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Eganathan/sethu/internal/store"
)

// Commands arrive from Telegram at commandsPath, proven by a secret header.
// Only the owner's own Telegram account is answered, and the list is fixed:
// there is nothing here that runs a shell, deletes or touches a key.
const (
	commandsPath   = "/telegram/commands"
	commandsSecret = "telegram:commands"
)

const wantedUpdates = `{"allowed_updates":["message","channel_post","my_chat_member"]}`

const commandHelp = `/status  disk, memory, events, traffic
/failures  what failed lately
/run PROJECT JOB  run a cron job now
/pause PROJECT JOB  stop a job
/resume PROJECT JOB  start it again`

type commandState struct {
	mu   sync.Mutex
	last int64 // the newest update handled: Telegram may send one again
}

type telegramUpdate struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		Text  string `json:"text"`
		Topic int    `json:"message_thread_id"`
		From  struct {
			ID        int64  `json:"id"`
			FirstName string `json:"first_name"`
			Username  string `json:"username"`
		} `json:"from"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
	} `json:"message"`
}

func (p *Platform) command(w http.ResponseWriter, r *http.Request) {
	secret := p.Defs.Secret(commandsSecret)
	if secret == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Telegram-Bot-Api-Secret-Token")), []byte(secret)) != 1 {
		p.fail(w, r, 401, "BAD_SIGNATURE", "The delivery did not verify.", false)
		return
	}
	var u telegramUpdate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxPayloadBytes)).Decode(&u); err != nil {
		p.fail(w, r, 400, "MALFORMED", "Not a Telegram update.", false)
		return
	}
	w.WriteHeader(200) // answered at once, or Telegram sends it again
	m := u.Message
	if m == nil || strconv.FormatInt(m.From.ID, 10) != p.Defs.Settings().TelegramUser || !strings.HasPrefix(m.Text, "/") {
		return
	}
	p.commands.mu.Lock()
	seen := u.ID <= p.commands.last
	if !seen {
		p.commands.last = u.ID
	}
	p.commands.mu.Unlock()
	if seen || !p.allow("telegram-commands") {
		return
	}
	chat := strconv.FormatInt(m.Chat.ID, 10)
	if m.Topic > 0 {
		chat += ":" + strconv.Itoa(m.Topic)
	}
	p.alerts.sending.Add(1)
	go func() {
		defer p.alerts.sending.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		if err := p.sendTo(ctx, chat, p.answer(ctx, m.Text)); err != nil {
			p.Log.Error("command reply", "err", err)
		}
	}()
}

// answer carries out one command and says what happened.
func (p *Platform) answer(ctx context.Context, text string) string {
	words := strings.Fields(text)
	name, _, _ := strings.Cut(strings.ToLower(words[0]), "@") // "/status@my_bot" in groups
	args := words[1:]
	switch name {
	case "/start", "/help":
		return commandHelp
	case "/status":
		report, err := p.statusReport("day")
		if err != nil {
			return "The status could not be read."
		}
		return report
	case "/failures":
		return p.recentFailures()
	case "/run", "/pause", "/resume":
		if len(args) != 2 {
			return "Use " + name + " PROJECT JOB"
		}
		job, ok := p.Defs.Job(args[1])
		if !ok || job.Project != args[0] {
			return "No job " + args[0] + " / " + args[1] + "."
		}
		if name == "/run" {
			return p.runAndWait(ctx, job.Project, job.ID, p.fire(job, "manual"))
		}
		job.Paused = name == "/pause"
		if err := p.Defs.PutJob(job, false); err != nil {
			return "That could not be saved."
		}
		return job.Project + " / " + job.ID + map[bool]string{true: " is paused.", false: " is running again."}[job.Paused]
	}
	return "I don't know that one.\n" + commandHelp
}

// runAndWait reports a run's outcome if it comes quickly.
func (p *Platform) runAndWait(ctx context.Context, project, job, id string) string {
	source := project + " / " + job
	if id == "" {
		return source + " could not be queued."
	}
	for range 40 {
		ev, err := p.Store.EventByID(id)
		if err != nil {
			break
		}
		switch {
		case ev.Status == "done":
			return strings.TrimSpace(source + " ran.\n" + ev.Output)
		case ev.LastError != "":
			return source + " failed: " + ev.LastError
		}
		select {
		case <-ctx.Done():
			return source + " is queued."
		case <-time.After(250 * time.Millisecond):
		}
	}
	return source + " is queued."
}

func (p *Platform) recentFailures() string {
	events, _, err := p.Store.ListEvents(store.EventFilter{Status: "dead"}, 0, 0, 10)
	if err != nil {
		return "The failures could not be read."
	}
	if len(events) == 0 {
		return "Nothing has failed."
	}
	var b strings.Builder
	for _, e := range events {
		at, _ := time.Parse(time.RFC3339, e.UpdatedAt)
		fmt.Fprintf(&b, "%s  %s / %s: %s\n", at.In(p.zone()).Format("2 Jan 15:04"), e.Project, e.Source, clip(e.LastError, 120))
	}
	return strings.TrimSpace(b.String())
}

// enableCommands points the bot at this server.
func (p *Platform) enableCommands(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL    string `json:"url"`
		UserID string `json:"user_id"`
	}
	if !p.decode(w, r, &in, 4096) {
		return
	}
	base, err := neturl.Parse(strings.TrimRight(in.URL, "/"))
	if err != nil || base.Scheme != "https" || base.Host == "" {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Telegram only delivers to a public https address.", false)
		return
	}
	if id, err := strconv.ParseInt(in.UserID, 10, 64); err != nil || id <= 0 {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Your Telegram user ID is a number.", false)
		return
	}
	secret := newSecret()
	body, _ := json.Marshal(map[string]any{"url": base.String() + commandsPath, "secret_token": secret, "allowed_updates": []string{"message"}})
	if _, err := p.telegramResult(r.Context(), "setWebhook", "application/json", bytes.NewReader(body)); err != nil {
		p.fail(w, r, 502, "TELEGRAM_FAILED", err.Error(), true)
		return
	}
	s := p.Defs.Settings()
	s.TelegramUser = in.UserID
	if err = p.Defs.SetSettings(s); err == nil {
		err = p.Defs.SetNamedSecret(commandsSecret, secret)
	}
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: map[string]bool{"on": true}})
}

func (p *Platform) disableCommands(w http.ResponseWriter, r *http.Request) {
	if _, err := p.telegramResult(r.Context(), "deleteWebhook", "application/json", strings.NewReader("{}")); err != nil {
		p.fail(w, r, 502, "TELEGRAM_FAILED", err.Error(), true)
		return
	}
	if err := p.Defs.SetNamedSecret(commandsSecret, ""); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

// telegramSenders lists who has written to the bot lately, to find your ID.
// Telegram gives this only while no webhook is set.
func (p *Platform) telegramSenders(w http.ResponseWriter, r *http.Request) {
	raw, err := p.telegramResult(r.Context(), "getUpdates", "application/json", strings.NewReader(wantedUpdates))
	if err != nil {
		p.fail(w, r, 502, "TELEGRAM_FAILED", err.Error(), true)
		return
	}
	var updates []telegramUpdate
	_ = json.Unmarshal(raw, &updates)
	type sender struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	seen, out := map[int64]bool{}, []sender{}
	for _, u := range updates {
		if m := u.Message; m != nil && !seen[m.From.ID] {
			seen[m.From.ID] = true
			out = append(out, sender{strconv.FormatInt(m.From.ID, 10), strings.TrimSpace(m.From.FirstName + " " + m.From.Username)})
		}
	}
	writeJSON(w, 200, envelope{Data: out, Page: &pageInfo{PageSize: len(out)}})
}

// telegramChannels lists the channels the bot has heard from, to find a
// private one's number. As with senders, only while commands are off.
func (p *Platform) telegramChannels(w http.ResponseWriter, r *http.Request) {
	raw, err := p.telegramResult(r.Context(), "getUpdates", "application/json", strings.NewReader(wantedUpdates))
	if err != nil {
		p.fail(w, r, 502, "TELEGRAM_FAILED", err.Error(), true)
		return
	}
	type about struct {
		Chat struct {
			ID    int64  `json:"id"`
			Type  string `json:"type"`
			Title string `json:"title"`
		} `json:"chat"`
	}
	var updates []struct {
		Post   *about `json:"channel_post"`
		Joined *about `json:"my_chat_member"`
	}
	_ = json.Unmarshal(raw, &updates)
	type channel struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	seen, out := map[int64]bool{}, []channel{}
	for _, u := range updates {
		for _, a := range []*about{u.Post, u.Joined} {
			if a != nil && a.Chat.Type == "channel" && !seen[a.Chat.ID] {
				seen[a.Chat.ID] = true
				out = append(out, channel{strconv.FormatInt(a.Chat.ID, 10), a.Chat.Title})
			}
		}
	}
	writeJSON(w, 200, envelope{Data: out, Page: &pageInfo{PageSize: len(out)}})
}

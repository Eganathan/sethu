package platform

import (
	"net/http"
	"strings"
	"unicode/utf8"
)

// Announcements: the bot posts to the owner's Telegram channel, so Telegram
// keeps the subscribers. It is on once a channel is named. A post cannot be
// quietly taken back, so there is a daily limit and no saying the same twice.

const (
	announcePerDay = 20
	announceLength = 3500
)

func (p *Platform) announce(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if !p.decode(w, r, &in, 16<<10) {
		return
	}
	channel := p.Defs.Settings().AnnounceChannel
	if channel == "" || p.Defs.Secret(telegramToken) == "" {
		p.fail(w, r, 409, "NOT_SET_UP", "Add Announcements under Artifacts, and the bot token under Connections, first.", false)
		return
	}
	text := strings.TrimSpace(in.Text)
	if text == "" || utf8.RuneCountInString(text) > announceLength {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Write 1 to 3500 characters.", false)
		return
	}
	// One at a time, so two callers cannot both pass the checks.
	p.announcing.Lock()
	defer p.announcing.Unlock()
	n, same, err := p.Store.PostedToday(text)
	switch {
	case err != nil:
		p.failed(w, r, err)
		return
	case same:
		p.fail(w, r, 409, "ALREADY_POSTED", "That was posted in the last 24 hours.", false)
		return
	case n >= announcePerDay:
		p.fail(w, r, 429, "DAILY_LIMIT", "Today's 20 posts are used. The day changes at midnight UTC.", false)
		return
	}
	if err := p.sendTo(r.Context(), channel, text); err != nil {
		p.fail(w, r, 502, "TELEGRAM_FAILED", err.Error(), true)
		return
	}
	by := "owner"
	if pr, _ := principalOf(r); pr.Project != "" {
		by = pr.Project + " / " + pr.Name
	}
	if err := p.Store.AddPost(by, text); err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 201, envelope{Data: map[string]any{"posted": true}})
}

func (p *Platform) announcements(w http.ResponseWriter, r *http.Request) {
	posts, err := p.Store.LastPost()
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: posts, Page: &pageInfo{PageSize: len(posts)}})
}

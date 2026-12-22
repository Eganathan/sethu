package platform

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/store"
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
	} else if pr.Name != auth.OwnerName {
		by = pr.Name // a Sethu key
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

const templatesMost = 20

func (p *Platform) postTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := p.Store.PostTemplates()
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: list, Page: &pageInfo{PageSize: len(list)}})
}

// savePostTemplate adds one, or replaces the one with the same name.
func (p *Platform) savePostTemplate(w http.ResponseWriter, r *http.Request) {
	var in store.PostTemplate
	if !p.decode(w, r, &in, 16<<10) {
		return
	}
	in.Name, in.Text = strings.TrimSpace(in.Name), strings.TrimSpace(in.Text)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 40 || in.Text == "" || utf8.RuneCountInString(in.Text) > announceLength {
		p.fail(w, r, 422, "VALIDATION_FAILED", "A template needs a name of up to 40 characters and 1 to 3500 characters of text.", false)
		return
	}
	list, err := p.Store.PostTemplates()
	if err != nil {
		p.failed(w, r, err)
		return
	}
	if len(list) >= templatesMost && !slices.ContainsFunc(list, func(t store.PostTemplate) bool { return t.Name == in.Name }) {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Keep at most 20 templates. Delete one first.", false)
		return
	}
	if err := p.Store.SavePostTemplate(in.Name, in.Text); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

func (p *Platform) deletePostTemplate(w http.ResponseWriter, r *http.Request) {
	err := p.Store.DeletePostTemplate(r.URL.Query().Get("name"))
	if errors.Is(err, store.ErrNotFound) {
		p.fail(w, r, 404, "NOT_FOUND", "No template by that name.", false)
		return
	}
	if err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

// removeAnnouncements forgets the channel, the templates and the last post.
func (p *Platform) removeAnnouncements(w http.ResponseWriter, r *http.Request) {
	s := p.Defs.Settings()
	s.AnnounceChannel = ""
	err := p.Defs.SetSettings(s)
	if err == nil {
		err = p.Store.ForgetAnnouncements()
	}
	if err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

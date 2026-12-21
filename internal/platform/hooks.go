package platform

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"

	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/definitions"
)

type webhookView struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Handler     string `json:"handler"`
	CallbackURL string `json:"callback_url,omitempty"`
	Message     string `json:"message,omitempty"`
	OnlyField   string `json:"only_field,omitempty"`
	OnlyValue   string `json:"only_value,omitempty"`
	Verify      string `json:"verify"`
	Script      string `json:"script,omitempty"`
	SendOutput  bool   `json:"send_output,omitempty"`
	Chat        string `json:"chat,omitempty"`
	Ready       bool   `json:"ready"` // false: it has no secret, so refuses everything
}

func viewWebhook(e config.Endpoint, secret string) webhookView {
	return webhookView{Name: e.Name, Path: "/hooks/" + e.Name, Handler: e.Handler, CallbackURL: e.CallbackURL,
		Message: e.Message, OnlyField: e.OnlyField, OnlyValue: e.OnlyValue, Script: e.Script, SendOutput: e.SendOutput, Chat: e.Chat, Verify: e.VerifyMode(), Ready: secret != "" || e.VerifyMode() == "none"}
}

func (p *Platform) webhookViews(project string) []webhookView {
	out := []webhookView{}
	for _, e := range p.Defs.Webhooks() {
		if e.Project == project {
			out = append(out, viewWebhook(e, p.secretOf(e)))
		}
	}
	return out
}

func newSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var chosenModes = []string{"signature", "telegram", "address"}

// reveal stores a new secret and answers with it, the only time it is shown.
func (p *Platform) reveal(w http.ResponseWriter, r *http.Request, status int, e config.Endpoint) {
	secret := newSecret()
	if err := p.Defs.SetSecret(e.Name, secret); err != nil {
		p.failed(w, r, err)
		return
	}
	view := viewWebhook(e, secret)
	if e.VerifyMode() == "address" {
		view.Path += "/" + secret
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, envelope{Data: map[string]any{"webhook": view, "secret": secret}})
}

func (p *Platform) createWebhook(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := p.Projects.Get(name); !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	var in struct {
		Name        string `json:"name"`
		Handler     string `json:"handler"`
		CallbackURL string `json:"callback_url"`
		Message     string `json:"message"`
		OnlyField   string `json:"only_field"`
		OnlyValue   string `json:"only_value"`
		Verify      string `json:"verify"`
		Script      string `json:"script"`
		SendOutput  bool   `json:"send_output"`
		Chat        string `json:"chat"`
	}
	if !p.decode(w, r, &in, 4096) {
		return
	}
	if !slices.Contains(chosenModes, in.Verify) {
		p.fail(w, r, 422, "VALIDATION_FAILED", "verify must be signature, telegram or address.", false)
		return
	}
	e := config.Endpoint{Name: in.Name, Project: name, Handler: in.Handler, CallbackURL: in.CallbackURL, Message: clip(in.Message, 1000), Verify: in.Verify,
		OnlyField: clip(strings.TrimSpace(in.OnlyField), 100), OnlyValue: clip(in.OnlyValue, 200),
		Script: in.Script, SendOutput: in.SendOutput, Chat: strings.TrimSpace(in.Chat)}
	if !p.scriptKnown(w, r, e.Handler, e.Script) {
		return
	}
	if err := p.Defs.PutWebhook(e, true); err != nil {
		p.failed(w, r, err)
		return
	}
	p.reveal(w, r, 201, e)
}

// hook finds a webhook of the project in the path.
func (p *Platform) hook(w http.ResponseWriter, r *http.Request) (config.Endpoint, bool) {
	e, ok := p.Defs.Webhook(r.PathValue("hook"))
	if !ok || e.Project != r.PathValue("name") {
		p.failed(w, r, definitions.ErrNotFound)
		return e, false
	}
	return e, true
}

func (p *Platform) updateWebhook(w http.ResponseWriter, r *http.Request) {
	e, ok := p.hook(w, r)
	if !ok {
		return
	}
	var in struct {
		Handler     *string `json:"handler"`
		CallbackURL *string `json:"callback_url"`
		Message     *string `json:"message"`
		OnlyField   *string `json:"only_field"`
		OnlyValue   *string `json:"only_value"`
		Verify      *string `json:"verify"`
		Script      *string `json:"script"`
		SendOutput  *bool   `json:"send_output"`
		Chat        *string `json:"chat"`
	}
	if !p.decode(w, r, &in, 4096) {
		return
	}
	if in.Handler != nil {
		e.Handler = *in.Handler
	}
	if in.CallbackURL != nil {
		e.CallbackURL = *in.CallbackURL
	}
	if in.Message != nil {
		e.Message = clip(*in.Message, 1000)
	}
	if in.OnlyField != nil {
		e.OnlyField = clip(strings.TrimSpace(*in.OnlyField), 100)
	}
	if in.OnlyValue != nil {
		e.OnlyValue = clip(*in.OnlyValue, 200)
	}
	set(&e.Script, in.Script)
	set(&e.SendOutput, in.SendOutput)
	set(&e.Chat, in.Chat)
	if (in.Handler != nil || in.Script != nil) && !p.scriptKnown(w, r, e.Handler, e.Script) {
		return
	}
	// A different way of proving the sender needs a new secret.
	changed := in.Verify != nil && *in.Verify != e.VerifyMode()
	if changed {
		if !slices.Contains(chosenModes, *in.Verify) {
			p.fail(w, r, 422, "VALIDATION_FAILED", "verify must be signature, telegram or address.", false)
			return
		}
		e.Verify, e.SecretEnv, e.AllowUnsigned = *in.Verify, "", false
	}
	if err := p.Defs.PutWebhook(e, false); err != nil {
		p.failed(w, r, err)
		return
	}
	if changed {
		p.reveal(w, r, 200, e)
		return
	}
	writeJSON(w, 200, envelope{Data: map[string]any{"webhook": viewWebhook(e, p.secretOf(e))}})
}

func (p *Platform) newWebhookSecret(w http.ResponseWriter, r *http.Request) {
	e, ok := p.hook(w, r)
	if !ok {
		return
	}
	if e.VerifyMode() == "none" {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Choose how the sender proves itself first.", false)
		return
	}
	p.reveal(w, r, 201, e)
}

func (p *Platform) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	e, ok := p.hook(w, r)
	if !ok {
		return
	}
	if err := p.Defs.DeleteWebhook(e.Name); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

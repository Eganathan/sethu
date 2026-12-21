package platform

import (
	"bytes"
	"encoding/json"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

var placeholder = regexp.MustCompile(`\{([a-z_]+(?:\.[A-Za-z0-9_-]+)*)\}`)

// Placeholders are the names a message may use, besides {payload.field}.
var Placeholders = []string{"date", "time", "weekday", "project", "name", "payload",
	"disk_free", "disk_used", "disk_total", "disk_percent", "memory_used", "memory_free",
	"uptime", "events_done", "events_failed", "version"}

// render fills a message's placeholders. An unknown name is left as written and
// reported; a payload field that did not arrive becomes "-".
func (p *Platform) render(message string, ev store.Event) (string, []string) {
	unknown := []string{}
	var payload any
	if ev.Payload != "" {
		dec := json.NewDecoder(strings.NewReader(ev.Payload))
		dec.UseNumber()
		_ = dec.Decode(&payload)
	}
	now := time.Now().In(p.zone())
	var values map[string]string // read once, and only if a message asks
	server := func(name string) string {
		if values == nil {
			values = p.serverValues()
		}
		return values[name]
	}
	out := placeholder.ReplaceAllStringFunc(message, func(found string) string {
		name := found[1 : len(found)-1]
		switch {
		case name == "date":
			return now.Format("2 Jan 2006")
		case name == "time":
			return now.Format("15:04")
		case name == "weekday":
			return now.Weekday().String()
		case name == "project":
			return ev.Project
		case name == "name":
			return ev.Source
		case name == "payload":
			return clip(pretty(ev.Payload), 3000)
		case strings.HasPrefix(name, "payload."):
			if v, ok := dig(payload, strings.Split(name, ".")[1:]); ok {
				return clip(v, 500)
			}
			unknown = append(unknown, name)
			return "-"
		case slices.Contains(Placeholders, name):
			return server(name)
		}
		unknown = append(unknown, name)
		return found
	})
	return out, unknown
}

func (p *Platform) serverValues() map[string]string {
	free, total, _, _ := hostStats(filepath.Dir(p.Cfg.DBPath))
	mem := readMemory()
	v := map[string]string{
		"disk_free": size(free), "disk_total": size(total), "disk_used": size(total - free), "disk_percent": "-",
		"memory_used": size(mem.InUse), "memory_free": "-",
		"uptime": ago(time.Since(p.started)), "version": Version,
		"events_done": "-", "events_failed": "-",
	}
	if total > 0 {
		v["disk_percent"] = strconv.FormatInt((total-free)*100/total, 10) + "%"
	}
	if mem.Total > 0 {
		v["memory_free"] = size(mem.Available)
	}
	if totals, err := p.Store.Since(time.Now().AddDate(0, 0, -1)); err == nil {
		v["events_done"], v["events_failed"] = strconv.Itoa(totals.Done), strconv.Itoa(totals.Failed)
	}
	return v
}

// dig follows a path of names and list positions into a decoded payload.
func dig(v any, path []string) (string, bool) {
	for _, step := range path {
		switch node := v.(type) {
		case map[string]any:
			next, ok := node[step]
			if !ok {
				return "", false
			}
			v = next
		case []any:
			i, err := strconv.Atoi(step)
			if err != nil || i < 0 || i >= len(node) {
				return "", false
			}
			v = node[i]
		default:
			return "", false
		}
	}
	switch node := v.(type) {
	case string:
		return node, true
	case nil:
		return "-", true
	}
	b, _ := json.Marshal(v)
	return string(b), true
}

// wanted reports whether a delivery passes a webhook's condition, and why not.
func wanted(e config.Endpoint, body string) (bool, string) {
	if e.OnlyField == "" {
		return true, ""
	}
	var payload any
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	_ = dec.Decode(&payload)
	got, found := dig(payload, strings.Split(e.OnlyField, "."))
	switch {
	case !found || got == "-":
		return false, "Skipped: " + e.OnlyField + " did not arrive."
	case e.OnlyValue != "" && got != e.OnlyValue:
		return false, "Skipped: " + e.OnlyField + " is " + clip(got, 80) + ", not " + e.OnlyValue + "."
	}
	return true, ""
}

func pretty(body string) string {
	var b bytes.Buffer
	if json.Indent(&b, []byte(body), "", "  ") == nil {
		return b.String()
	}
	return body
}

// notice is the message for an event. A written message is sent as written,
// placeholders filled; with none, the name and what a webhook received.
func (p *Platform) notice(message string, ev store.Event) string {
	if message != "" {
		text, _ := p.render(message, ev)
		return text
	}
	head := ev.Project + " / " + ev.Source
	if ev.Type != "webhook" || ev.Payload == "" {
		return head
	}
	return head + "\n\n" + pretty(ev.Payload)
}

// preview fills a message as it would be sent, using the payload given or the
// last one the webhook received.
func (p *Platform) preview(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("name")
	if _, ok := p.Projects.Get(project); !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	var in struct {
		Name    string `json:"name"`
		Message string `json:"message"`
		Payload string `json:"payload"`
	}
	if !p.decode(w, r, &in, MaxPayloadBytes) {
		return
	}
	ev := store.Event{Project: project, Source: in.Name, Type: "cron", Payload: in.Payload}
	if _, ok := p.Defs.Webhook(in.Name); ok {
		ev.Type = "webhook"
		if ev.Payload == "" {
			last, err := p.Store.LastPayload(project, in.Name)
			if err != nil {
				p.failed(w, r, err)
				return
			}
			ev.Payload = last
		}
	}
	_, unknown := p.render(in.Message, ev)
	writeJSON(w, 200, envelope{Data: map[string]any{"text": p.notice(in.Message, ev), "unknown": unknown, "payload": ev.Payload}})
}

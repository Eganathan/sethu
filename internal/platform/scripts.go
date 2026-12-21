package platform

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Eganathan/sethu/internal/store"
)

// Scripts are files in one folder on the server. The UI runs them; it can
// write them only if the server's own configuration says so, because whoever
// can write a script can run any command as Sethu's user.

const (
	ScriptTimeout = time.Minute
	maxScript     = 64 << 10
	maxOutput     = 16 << 10
)

var scriptName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func (p *Platform) scriptsDir() string {
	dir := p.Cfg.ScriptsDir
	if dir == "" {
		dir = filepath.Join(filepath.Dir(p.Cfg.DBPath), "scripts")
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// scripts lists the files that can be run.
func (p *Platform) scripts() []string {
	entries, err := os.ReadDir(p.scriptsDir())
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, e := range entries {
		info, err := os.Stat(filepath.Join(p.scriptsDir(), e.Name()))
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 && scriptName.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// tail keeps the end of what a script prints, where the error usually is.
type tail struct {
	b   []byte
	cut bool
}

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if over := len(t.b) - maxOutput; over > 0 {
		t.b, t.cut = t.b[over:], true
	}
	return len(p), nil
}

func (t *tail) String() string {
	s := strings.TrimSpace(strings.ToValidUTF8(string(t.b), "?"))
	if t.cut {
		s = "…" + s
	}
	return s
}

// runScript runs one script with the event's payload on standard input. It is
// given a bare environment, so none of Sethu's own secrets are in it.
func (p *Platform) runScript(ctx context.Context, name string, ev store.Event) (string, error) {
	if !slices.Contains(p.scripts(), name) {
		return "", fmt.Errorf("no script called %q, or it is not executable", name)
	}
	ctx, cancel := context.WithTimeout(ctx, p.ScriptTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(p.scriptsDir(), name))
	cmd.Dir = p.scriptsDir()
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + p.scriptsDir(), "LANG=C.UTF-8",
		"SETHU_PROJECT=" + ev.Project, "SETHU_NAME=" + ev.Source, "SETHU_EVENT_ID=" + ev.ID}
	cmd.Stdin = strings.NewReader(ev.Payload)
	out := &tail{}
	cmd.Stdout, cmd.Stderr = out, out
	killGroup(cmd) // a script's own children end with it
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out.String(), fmt.Errorf("stopped after %s", p.ScriptTimeout)
	}
	if err != nil {
		return out.String(), fmt.Errorf("the script failed: %w", err)
	}
	return out.String(), nil
}

// scriptKnown answers 422 when a script handler names no runnable script.
func (p *Platform) scriptKnown(w http.ResponseWriter, r *http.Request, handler, name string) bool {
	if handler == "script" && !slices.Contains(p.scripts(), name) {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Choose a script from the server's scripts folder.", false)
		return false
	}
	return true
}

type scriptView struct {
	Name   string   `json:"name"`
	UsedBy []string `json:"used_by"`
}

func (p *Platform) scriptUsers(name string) []string {
	out := []string{}
	for _, j := range p.Defs.Jobs() {
		if j.Handler == "script" && j.Script == name {
			out = append(out, j.Project+" / "+j.ID)
		}
	}
	for _, e := range p.Defs.Webhooks() {
		if e.Handler == "script" && e.Script == name {
			out = append(out, e.Project+" / "+e.Name)
		}
	}
	return out
}

func (p *Platform) listScripts(w http.ResponseWriter, r *http.Request) {
	out := []scriptView{}
	for _, name := range p.scripts() {
		out = append(out, scriptView{name, p.scriptUsers(name)})
	}
	writeJSON(w, 200, envelope{Data: map[string]any{"scripts": out, "editing": p.Cfg.ScriptEditing, "folder": p.scriptsDir()}})
}

// testScript runs a script now and answers with what it printed.
func (p *Platform) testScript(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("script")
	if !slices.Contains(p.scripts(), name) {
		p.fail(w, r, 404, "NOT_FOUND", "No such script.", false)
		return
	}
	output, err := p.runScript(r.Context(), name, store.Event{Source: name, Type: "manual"})
	problem := ""
	if err != nil {
		problem = err.Error()
	}
	writeJSON(w, 200, envelope{Data: map[string]any{"output": output, "error": problem}})
}

// editable answers for the reading and writing of script files, which the
// server's configuration must allow.
func (p *Platform) editable(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !p.Cfg.ScriptEditing {
		p.fail(w, r, 403, "EDITING_OFF", "Writing scripts from the browser is off. Turn it on in the server's configuration.", false)
		return "", false
	}
	name := r.PathValue("script")
	if !scriptName.MatchString(name) {
		p.fail(w, r, 422, "VALIDATION_FAILED", "A script name is letters, digits, . _ and -.", false)
		return "", false
	}
	return filepath.Join(p.scriptsDir(), name), true
}

func (p *Platform) readScript(w http.ResponseWriter, r *http.Request) {
	path, ok := p.editable(w, r)
	if !ok {
		return
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		p.fail(w, r, 404, "NOT_FOUND", "No such script.", false)
		return
	}
	if err != nil || len(b) > maxScript {
		p.fail(w, r, 500, "SERVER_ERROR", "The script could not be read.", false)
		return
	}
	writeJSON(w, 200, envelope{Data: map[string]string{"content": string(b)}})
}

func (p *Platform) writeScript(w http.ResponseWriter, r *http.Request) {
	path, ok := p.editable(w, r)
	if !ok {
		return
	}
	var in struct {
		Content string `json:"content"`
	}
	if !p.decode(w, r, &in, 2*maxScript) {
		return
	}
	content := strings.ReplaceAll(in.Content, "\r\n", "\n")
	if !strings.HasPrefix(content, "#!") || len(content) > maxScript {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Start with a line such as #!/bin/sh, and keep it under 64 KB.", false)
		return
	}
	err := os.MkdirAll(p.scriptsDir(), 0o750)
	if err == nil {
		err = os.WriteFile(path+".new", []byte(content), 0o750)
	}
	if err == nil {
		err = os.Chmod(path+".new", 0o750)
	}
	if err == nil {
		err = os.Rename(path+".new", path)
	}
	if err != nil {
		p.Log.Error("write script", "err", err)
		p.fail(w, r, 500, "SERVER_ERROR", "Sethu cannot write to the scripts folder. Give its user write access.", false)
		return
	}
	p.Log.Warn("script written from the browser", "script", r.PathValue("script"))
	w.WriteHeader(204)
}

func (p *Platform) deleteScript(w http.ResponseWriter, r *http.Request) {
	path, ok := p.editable(w, r)
	if !ok {
		return
	}
	if users := p.scriptUsers(r.PathValue("script")); len(users) > 0 {
		p.fail(w, r, 409, "IN_USE", "Still used by "+strings.Join(users, ", ")+".", false)
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

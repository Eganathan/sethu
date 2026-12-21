package platform

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Eganathan/sethu/internal/backup"
	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

func script(t *testing.T, p *Platform, name, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(p.scriptsDir(), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.scriptsDir(), name), []byte("#!/bin/sh\n"+body+"\n"), mode); err != nil {
		t.Fatal(err)
	}
}

func TestScripts(t *testing.T) {
	p, b, as := withBot(t)
	t.Setenv("SETHU_SECRET_THING", "must-not-leak")
	script(t, p, "hello", `echo "hello from $SETHU_PROJECT/$SETHU_NAME"; cat; env | grep -c SECRET_THING; true`, 0o750)
	script(t, p, "broken", `echo "disk is on fire" >&2; exit 3`, 0o750)
	script(t, p, "slow", `sleep 30 & sleep 30`, 0o750)
	script(t, p, "notes.txt", `echo no`, 0o640)
	const jobs = "/api/v1/projects/tools/jobs"
	as(422, "POST", jobs, `{"id":"x","schedule":"0 9 * * *","handler":"script","script":"nope"}`)
	as(422, "POST", jobs, `{"id":"x","schedule":"0 9 * * *","handler":"script","script":"notes.txt"}`)
	as(422, "POST", jobs, `{"id":"x","schedule":"0 9 * * *","handler":"script","script":"../../bin/sh"}`)
	as(201, "POST", jobs, `{"id":"greet","schedule":"0 9 * * *","handler":"script","script":"hello","send_output":true,"message":"Output:"}`)
	run := func(source, kind, payload string) store.Event {
		ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: kind, Source: source, Payload: payload})
		if err != nil {
			t.Fatal(err)
		}
		p.handle(context.Background(), ev)
		p.alerts.sending.Wait()
		got, _ := p.Store.EventByID(ev.ID)
		return got
	}
	// The script sees the event on its input and nothing of Sethu's environment.
	ev := run("greet", "manual", `{"n":1}`)
	if ev.Status != "done" || ev.Output != "hello from tools/greet\n{\"n\":1}0" {
		t.Fatalf("run: %+v", ev)
	}
	if len(b.messages) != 1 || !strings.Contains(b.messages[0], "Output:") || !strings.Contains(b.messages[0], "hello from") {
		t.Fatalf("sent: %q", b.messages)
	}
	// A failure is final at once, and says what the script said.
	define(t, p, config.Endpoint{Name: "deploy", Project: "tools", Handler: "script", Script: "broken", AllowUnsigned: true})
	ev = run("deploy", "webhook", `{}`)
	if ev.Status != "dead" || ev.Attempts != 1 || !strings.Contains(ev.LastError, "disk is on fire") {
		t.Fatalf("failure: %+v", ev)
	}
	p.ScriptTimeout = 300 * time.Millisecond
	define(t, p, config.Endpoint{Name: "wait", Project: "tools", Handler: "script", Script: "slow", AllowUnsigned: true})
	start := time.Now()
	if ev = run("wait", "webhook", `{}`); !strings.Contains(ev.LastError, "stopped after") || time.Since(start) > 10*time.Second {
		t.Fatalf("timeout: %+v after %s", ev, time.Since(start))
	}
	p.ScriptTimeout = ScriptTimeout

	// Test from the browser; writing is off unless the server allows it.
	if got := as(200, "POST", "/api/v1/scripts/broken/run", ""); !strings.Contains(got["output"].(string), "on fire") || got["error"] == "" {
		t.Fatalf("test run: %v", got)
	}
	list := as(200, "GET", "/api/v1/scripts", "")
	if list["editing"] != false || !strings.Contains(toJSON(list["scripts"]), `"tools / greet"`) || strings.Contains(toJSON(list), "notes.txt") {
		t.Fatalf("list: %v", list)
	}
	as(403, "PUT", "/api/v1/scripts/new", `{"content":"#!/bin/sh\necho hi"}`)
	as(403, "GET", "/api/v1/scripts/hello", "")
	p.Cfg.ScriptEditing = true
	as(422, "PUT", "/api/v1/scripts/new", `{"content":"echo no interpreter"}`)
	as(422, "PUT", "/api/v1/scripts/.hidden", `{"content":"#!/bin/sh"}`)
	as(204, "PUT", "/api/v1/scripts/new", `{"content":"#!/bin/sh\r\necho written"}`)
	if got := as(200, "POST", "/api/v1/scripts/new/run", ""); got["output"] != "written" {
		t.Fatalf("written script: %v", got)
	}
	as(409, "DELETE", "/api/v1/scripts/hello", "")
	as(204, "DELETE", "/api/v1/scripts/new", "")

	// Scripts travel with a backup.
	var out cappedBuffer
	out.limit = 1 << 24
	if err := p.writeBackup(&out); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := backup.Restore(out.data, "", dir, "sethu.db"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(dir, "scripts", "hello")); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("script not restored as a program: %v", err)
	}
}

func TestAnInterruptedScriptIsNotRunAgain(t *testing.T) {
	p, _ := testPlatform(t)
	_ = p.Defs.DeleteJob("daily-check")
	marker := filepath.Join(t.TempDir(), "ran")
	script(t, p, "once", "echo x >> "+marker, 0o750)
	define(t, p, config.Endpoint{Name: "hook", Project: "tools", Handler: "script", Script: "once", AllowUnsigned: true})
	define(t, p, config.Endpoint{Name: "plain", Project: "tools", Handler: "log", AllowUnsigned: true})
	var ids []string
	for _, source := range []string{"hook", "plain"} {
		ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "webhook", Source: source, Payload: "{}"})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok, _ := p.Store.ClaimNext(); !ok { // claimed, then the server dies
			t.Fatal("no claim")
		}
		ids = append(ids, ev.ID)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for i := 0; i < 100; i++ {
		if got, _ := p.Store.EventByID(ids[1]); got.Status == "done" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got, _ := p.Store.EventByID(ids[0]); got.Status != "dead" || !strings.Contains(got.LastError, "restart") {
		t.Fatalf("the script event: %+v", got)
	}
	if got, _ := p.Store.EventByID(ids[1]); got.Status != "done" {
		t.Fatalf("other events still run again: %+v", got)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("the script ran again")
	}
}

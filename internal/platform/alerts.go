package platform

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// A source that keeps failing is reported at most this often.
const alertEvery = time.Hour

type alerts struct {
	mu      sync.Mutex
	sent    map[string]time.Time
	skipped map[string]int
	sending sync.WaitGroup
}

// alert tells the owner on Telegram that something gave up. It never carries
// what was received, only what failed and why.
// project is "" for the server's own tasks.
func (p *Platform) alert(project, name, problem string) {
	if p.Defs.Settings().AlertsOff || p.Defs.Secret(telegramToken) == "" || p.chatFor(project) == "" {
		return
	}
	source := name
	if project != "" {
		source = project + " / " + name
	}
	a := &p.alerts
	a.mu.Lock()
	if time.Since(a.sent[source]) < alertEvery {
		a.skipped[source]++
		a.mu.Unlock()
		return
	}
	more := a.skipped[source]
	a.sent[source], a.skipped[source] = time.Now(), 0
	a.mu.Unlock()

	text := "Sethu: " + source + " failed.\n" + problem
	if more > 0 {
		text += fmt.Sprintf("\n(%d more since the last message)", more)
	}
	a.sending.Add(1)
	go func() { // a slow Telegram must not hold up the worker
		defer a.sending.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := p.sendMessage(ctx, project, text, "failure"); err != nil {
			p.Log.Error("alert", "source", source, "err", err)
		}
	}()
}

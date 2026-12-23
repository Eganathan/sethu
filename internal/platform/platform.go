// Package platform wires ingest, workers and the scheduler into one
// event pipeline: an event happens, a handler runs, the outcome is logged.
package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	neturl "net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/definitions"
	"github.com/Eganathan/sethu/internal/projects"
	"github.com/Eganathan/sethu/internal/smriti"
	"github.com/Eganathan/sethu/internal/store"
)

// quota is what a project's items and records may take, in bytes.
func (p *Platform) quota() int64 {
	if mb := p.Defs.Settings().StoreMB; mb > 0 {
		return int64(mb) << 20
	}
	return p.Quota
}

// ratePerMinute is what one credential or webhook may send.
func (p *Platform) ratePerMinute() int {
	if n := p.Defs.Settings().RatePerMinute; n > 0 {
		return n
	}
	return RatePerMinute
}

// OwnerKeyFile holds the first owner key, beside the database, until the owner
// removes it.
const OwnerKeyFile = "owner.key"

// Version is what the server reports about itself; releases set it.
var Version = "0.2.0-dev"

// Documented bounds. Going over one names the bound.
const (
	MaxPayloadBytes = 256 << 10
	DefaultPageSize = 20
	MaxPageSize     = 50
	RatePerMinute   = 600
	StoreQuotaBytes = 25 << 20 // each project's store and tables
	// Finished events kept per project, whichever bound is reached first.
	MaxEvents     = 2000
	MaxEventBytes = 10 << 20
)

type Platform struct {
	Cfg      config.Config
	Store    *store.Store
	Projects *projects.Store
	Defs     *definitions.Store
	Resolver auth.Resolver
	Log      *slog.Logger
	Client   *http.Client // for http_callback handlers
	Quota    int64        // bytes a project's store may hold
	// TelegramAPI is the bot API's address; tests point it elsewhere.
	TelegramAPI   string
	GeminiAPI     string // the model's address; tests point it elsewhere
	ScriptTimeout time.Duration
	lastBackup    atomic.Pointer[backupNote]
	alerts        alerts
	commands      commandState
	codes         signInCodes
	announcing    sync.Mutex
	GitHubAPI     string // tests point it elsewhere
	smriti        smriti.Files
	smritiSyncing sync.Mutex
	smritiSynced  time.Time // under smritiSyncing

	failures rateWindow // wrong keys in the current minute
	meter    meter
	started  time.Time

	wake   chan struct{}
	limits sync.Map     // credential name -> *rateWindow
	writes sync.RWMutex // record writes share it; publishing takes it alone

	// NewVerifier builds the sign-in token checker for a Firebase project.
	NewVerifier func(projectID string) auth.Verifier
	verifierMu  sync.Mutex
	verifierID  string
	verifier    auth.Verifier
}

type rateWindow struct {
	mu    sync.Mutex
	start time.Time
	count int
}

func New(cfg config.Config, st *store.Store, prj *projects.Store, defs *definitions.Store) *Platform {
	p := &Platform{Cfg: cfg, Store: st, Projects: prj, Defs: defs, Log: slog.Default(),
		Client: &http.Client{Timeout: 10 * time.Second}, Quota: StoreQuotaBytes, TelegramAPI: "https://api.telegram.org", GeminiAPI: "https://generativelanguage.googleapis.com", ScriptTimeout: ScriptTimeout,
		GitHubAPI: "https://api.github.com",
		started:   time.Now(), wake: make(chan struct{}, 1),
		alerts: alerts{sent: map[string]time.Time{}, skipped: map[string]int{}, failing: map[string]bool{}}}
	p.Resolver = auth.Resolver{Store: st, Identities: cfg.Identities}
	p.NewVerifier = func(id string) auth.Verifier { return &auth.FirebaseVerifier{ProjectID: id} }
	return p
}

func (p *Platform) Wake() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Run starts workers and the scheduler; blocks until ctx is cancelled.
// Idle until something arrives: workers park on the wake channel, the
// scheduler parks on a timer (never polling).
func (p *Platform) Run(ctx context.Context) {
	// Anything still "running" was cut off by a crash or restart. A script is
	// not run again by itself: it may be what brought the server down, and it
	// may not be safe to run twice. The rest is run again.
	p.dropInterruptedScripts()
	if n, err := p.Store.Requeue(); err != nil {
		p.Log.Error("requeue", "err", err)
	} else if n > 0 {
		p.Log.Warn("requeued interrupted events", "count", n)
	}
	for _, t := range p.Defs.Tables("") {
		p.index(t)
	}
	var wg sync.WaitGroup
	for i := 0; i < p.Cfg.Workers; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); p.worker(ctx) }()
	}
	wg.Add(1)
	go func() { defer wg.Done(); p.scheduler(ctx) }()
	p.Wake() // drain anything left from before a restart
	<-ctx.Done()
	wg.Wait()
	p.alerts.sending.Wait()
}

func (p *Platform) worker(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		ev, ok, err := p.Store.ClaimNext()
		if ok {
			p.Wake() // a sleeping worker can take the next one
			// Shutdown lets the current event finish (the client timeout bounds it).
			p.handle(context.WithoutCancel(ctx), ev)
			continue
		}
		// Nothing due: sleep until woken, or until the next retry falls due.
		var alarm <-chan time.Time
		if err != nil {
			p.Log.Error("claim", "err", err)
			alarm = time.After(5 * time.Second)
		} else if at, waiting := p.Store.NextRetry(); waiting {
			alarm = time.After(max(time.Until(at), time.Second))
		}
		select {
		case <-ctx.Done():
			return
		case <-p.wake:
		case <-alarm:
		}
	}
}

func (p *Platform) handle(ctx context.Context, ev store.Event) {
	handler, callback, message, period := "log", "", "", ""
	script, sendOutput := "", false
	// A definition only applies to its own project: a name freed and taken by
	// another project must not receive the old one's events.
	if ev.Type == "webhook" {
		if ep, ok := p.Defs.Webhook(ev.Source); ok && ep.Project == ev.Project {
			handler, callback, message = ep.Handler, ep.CallbackURL, ep.Message
			script, sendOutput = ep.Script, ep.SendOutput
			if pass, why := wanted(ep, ev.Payload); !pass {
				handler = "skip"
				if err := p.Store.SetOutput(ev.ID, why); err != nil {
					p.Log.Error("output", "err", err)
				}
			}
		}
	} else if job, ok := p.Defs.Job(ev.Source); ok && job.Project == ev.Project {
		handler, callback, message, period = job.Handler, job.CallbackURL, job.Message, job.Period
		script, sendOutput = job.Script, job.SendOutput
	}
	var err error
	switch handler {
	case "skip": // recorded, and nothing else to do
	case "script":
		err = p.scripted(ctx, ev, script, message, sendOutput)
	case "http_callback":
		err = p.callback(ctx, callback, ev)
	case "telegram":
		err = p.sendAbout(ctx, ev.Project, ev.Source, p.notice(message, ev))
	case "report":
		err = p.report(ctx, ev, message, period)
	case "check":
		job, _ := p.Defs.Job(ev.Source)
		var result string
		result, err = p.checkPage(ctx, job)
		if serr := p.Store.SetOutput(ev.ID, result); serr != nil {
			p.Log.Error("output", "err", serr)
		}
	default: // log: record only; payload never written to logs
		p.Log.Info("event", "id", ev.ID, "project", ev.Project, "type", ev.Type, "source", ev.Source)
	}
	if err == nil {
		_ = p.Store.Complete(ev.ID)
		p.count(ev, false)
		p.recovered(ev.Project, ev.Source)
		p.trim(ev.Project)
		return
	}
	attempts := p.Cfg.MaxAttempts
	if handler == "script" {
		attempts = 1 // a script may not be safe to run twice; replay it by hand
	}
	dead, ferr := p.Store.Fail(ev.ID, ev.Attempts, attempts, err.Error())
	if ferr != nil {
		p.Log.Error("fail-record", "id", ev.ID, "err", ferr)
	}
	if dead {
		p.Log.Warn("event dead-lettered", "id", ev.ID, "source", ev.Source)
		p.count(ev, true)
		p.alert(ev.Project, ev.Source, fmt.Sprintf("Gave up after %d tries: %s", ev.Attempts+1, clip(err.Error(), 300)))
		p.trim(ev.Project)
	}
}

func (p *Platform) count(ev store.Event, failed bool) {
	if err := p.Store.CountOutcome(ev.Project, ev.Source, failed); err != nil {
		p.Log.Error("count", "err", err)
	}
}

// report writes the server's status, keeps it on the event, and sends it to
// Telegram when that is set up.
func (p *Platform) report(ctx context.Context, ev store.Event, heading, period string) error {
	text, err := p.statusReport(period)
	if err != nil {
		return err
	}
	if heading != "" {
		head, _ := p.render(heading, ev)
		text = head + "\n\n" + text
	}
	send := p.sendAbout(ctx, ev.Project, ev.Source, text, "report")
	if errors.Is(send, errNoTelegram) || p.Defs.Secret(telegramToken) == "" {
		text += "\n\n(Telegram is not set up, so this was not sent.)"
		send = nil
	}
	if err := p.Store.SetOutput(ev.ID, text); err != nil {
		return err
	}
	return send
}

// scripted runs a script, keeps what it printed and, if asked, sends it.
func (p *Platform) scripted(ctx context.Context, ev store.Event, script, heading string, send bool) error {
	output, err := p.runScript(ctx, script, ev)
	if serr := p.Store.SetOutput(ev.ID, output); serr != nil {
		p.Log.Error("output", "err", serr)
	}
	if err != nil {
		if output != "" {
			err = fmt.Errorf("%w: %s", err, clip(lastLines(output, 3), 200))
		}
		return err
	}
	if !send || output == "" {
		return nil
	}
	if heading != "" {
		head, _ := p.render(heading, ev)
		output = head + "\n\n" + output
	}
	if err := p.sendAbout(ctx, ev.Project, ev.Source, output); err != nil {
		return fmt.Errorf("it ran, but: %w", err)
	}
	return nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	return strings.Join(lines[max(len(lines)-n, 0):], " / ")
}

func (p *Platform) dropInterruptedScripts() {
	running, _, err := p.Store.ListEvents(store.EventFilter{Status: "running"}, 0, 0, 100)
	if err != nil {
		p.Log.Error("interrupted", "err", err)
		return
	}
	for _, ev := range running {
		handler := ""
		if e, ok := p.Defs.Webhook(ev.Source); ok && ev.Type == "webhook" && e.Project == ev.Project {
			handler = e.Handler
		} else if j, ok := p.Defs.Job(ev.Source); ok && ev.Type != "webhook" && j.Project == ev.Project {
			handler = j.Handler
		}
		if handler != "script" {
			continue
		}
		const why = "stopped by a restart while running; replay it if that is safe"
		if _, err := p.Store.Fail(ev.ID, ev.Attempts, 1, why); err != nil {
			p.Log.Error("interrupted", "id", ev.ID, "err", err)
			continue
		}
		p.count(ev, true)
		p.alert(ev.Project, ev.Source, why)
	}
}

// trim holds a project's event history to its bounds as events finish, so a
// busy webhook cannot fill the disk before the daily cleanup.
func (p *Platform) trim(project string) {
	if err := p.Store.TrimEvents(project, MaxEvents, MaxEventBytes); err != nil {
		p.Log.Error("trim events", "err", err)
	}
}

func (p *Platform) callback(ctx context.Context, url string, ev store.Event) error {
	if url == "" {
		return errors.New("http_callback handler has no callback_url")
	}
	body, _ := json.Marshal(map[string]any{
		"id": ev.ID, "project": ev.Project, "type": ev.Type, "source": ev.Source,
		"payload": json.RawMessage(orJSON(ev.Payload)),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", ev.ID)
	if secret := p.Defs.Secret(signingName(ev.Project)); secret != "" {
		req.Header.Set(signatureHeader, sign(secret, body))
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		// The address may carry a secret; keep it out of the log and alerts.
		var u *neturl.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("callback could not be reached: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("callback answered %d", resp.StatusCode)
	}
	return nil
}

func orJSON(s string) string {
	if json.Valid([]byte(s)) {
		return s
	}
	b, _ := json.Marshal(s)
	return string(b)
}

package platform

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Eganathan/sethu/internal/store"
)

// meter counts traffic in memory and writes it down now and then, so counting
// does not cost a database write per request.
type meter struct{ requests, in, out atomic.Int64 }

type countingWriter struct {
	http.ResponseWriter
	n int64
}

func (c *countingWriter) Write(b []byte) (int, error) {
	n, err := c.ResponseWriter.Write(b)
	c.n += int64(n)
	return n, err
}

// withUsage counts bodies only, not headers or encryption: the provider's own
// figure is the one that bills.
func (p *Platform) withUsage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cw := &countingWriter{ResponseWriter: w}
		next.ServeHTTP(cw, r)
		p.meter.in.Add(max(r.ContentLength, 0))
		p.meter.out.Add(cw.n)
		if p.meter.requests.Add(1) >= 500 {
			p.Flush()
		}
	})
}

// Flush writes the counted traffic to the database.
func (p *Platform) Flush() {
	u := store.Usage{Month: time.Now().UTC().Format("2006-01"),
		Requests: p.meter.requests.Swap(0), BytesIn: p.meter.in.Swap(0), BytesOut: p.meter.out.Swap(0)}
	if u.Requests == 0 {
		return
	}
	if err := p.Store.AddUsage(u); err != nil {
		p.Log.Error("usage", "err", err)
	}
}

type memory struct {
	InUse     int64 `json:"in_use_bytes"`
	Peak      int64 `json:"peak_bytes,omitempty"`
	Total     int64 `json:"server_total_bytes,omitempty"`
	Available int64 `json:"server_available_bytes,omitempty"`
}

// readMemory uses the resident size where the system reports it (Linux), and
// otherwise what the Go runtime holds.
func readMemory() memory {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	out := memory{InUse: int64(m.Sys - m.HeapReleased)}
	if b, err := os.ReadFile("/proc/self/statm"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 1 {
			if pages, err := strconv.ParseInt(f[1], 10, 64); err == nil {
				out.InUse = pages * int64(os.Getpagesize())
			}
		}
	}
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			kb, _ := strconv.ParseInt(f[1], 10, 64)
			switch f[0] {
			case "MemTotal:":
				out.Total = kb << 10
			case "MemAvailable:":
				out.Available = kb << 10
			}
		}
	}
	return out
}

func (p *Platform) system(w http.ResponseWriter, r *http.Request) {
	p.Flush()
	size, err := p.Store.Size()
	if err != nil {
		p.failed(w, r, err)
		return
	}
	counts, err := p.Store.Counts("")
	if err != nil {
		p.failed(w, r, err)
		return
	}
	usage, err := p.Store.UsageByMonth()
	if err != nil {
		p.failed(w, r, err)
		return
	}
	mem := readMemory()
	address := ""
	if a, ok := p.clientIP(r); ok {
		address = a.String()
	}
	free, total, peak, cpu := hostStats(filepath.Dir(p.Cfg.DBPath))
	mem.Peak = peak
	notReady := []string{}
	for _, e := range p.Defs.Webhooks() {
		if e.VerifyMode() != "none" && p.secretOf(e) == "" {
			notReady = append(notReady, e.Name)
		}
	}
	writeJSON(w, 200, envelope{Data: map[string]any{
		"version":            Version,
		"started_at":         p.started.UTC().Format(time.RFC3339),
		"uptime_seconds":     int64(time.Since(p.started).Seconds()),
		"memory":             mem,
		"cpu_seconds":        cpu,
		"goroutines":         runtime.NumGoroutine(),
		"disk":               map[string]int64{"free_bytes": free, "total_bytes": total},
		"database":           size,
		"events":             counts,
		"projects":           len(p.Projects.List()),
		"webhooks":           len(p.Defs.Webhooks()),
		"jobs":               len(p.Defs.Jobs()),
		"webhooks_not_ready": notReady,
		"key_file":           p.keyFile() != "",
		"telegram_token_set": p.Defs.Secret(telegramToken) != "",
		"gemini_key_set":     p.Defs.Secret(geminiKey) != "",
		"ai_calls_today":     p.Store.AICallsToday(),
		"commands_on":        p.Defs.Secret(commandsSecret) != "",
		"two_factor":         p.twoFactorOn(),
		"passphrase_set":     p.Defs.Secret(backupPassphrase) != "",
		"last_backup":        p.lastBackup.Load(),
		"your_address":       address,
		"your_host":          p.host(r),
		"usage":              usage,
		"settings":           p.Defs.Settings(),
		"store_quota_bytes":  p.quota(),
		"rate_per_minute":    p.ratePerMinute(),
	}})
}

// keyFile is the path of the first owner key if it is still on disk.
func (p *Platform) keyFile() string {
	path := filepath.Join(filepath.Dir(p.Cfg.DBPath), OwnerKeyFile)
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// removeKeyFile deletes it once the owner has saved the key.
func (p *Platform) removeKeyFile(w http.ResponseWriter, r *http.Request) {
	if path := p.keyFile(); path != "" {
		if err := os.Remove(path); err != nil {
			p.failed(w, r, err)
			return
		}
	}
	w.WriteHeader(204)
}

// updateSettings changes what is sent and leaves the rest.
func (p *Platform) updateSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		EventDays       *int      `json:"event_days"`
		FirebaseProject *string   `json:"firebase_project"`
		AllowedSites    *[]string `json:"allowed_sites"`
		StoreMB         *int      `json:"store_mb"`
		RatePerMinute   *int      `json:"rate_per_minute"`
		TelegramChat    *string   `json:"telegram_chat"`
		AnnounceChannel *string   `json:"announce_channel"`
		AIModel         *string   `json:"ai_model"`
		AIPerDay        *int      `json:"ai_per_day"`
		BackupEvery     *string   `json:"backup_every"`
		AlertsOff       *bool     `json:"alerts_off"`
		Timezone        *string   `json:"timezone"`
		APIDomain       *string   `json:"api_domain"`
		TrustProxy      *bool     `json:"trust_proxy"`
		Blocked         *[]string `json:"blocked"`
		// Written, never read back. "" removes.
		TelegramToken    *string `json:"telegram_token"`
		GeminiKey        *string `json:"gemini_key"`
		BackupPassphrase *string `json:"backup_passphrase"`
	}
	if !p.decode(w, r, &in, 8192) {
		return
	}
	s := p.Defs.Settings()
	set(&s.EventDays, in.EventDays)
	set(&s.FirebaseProject, in.FirebaseProject)
	set(&s.AllowedSites, in.AllowedSites)
	set(&s.StoreMB, in.StoreMB)
	set(&s.RatePerMinute, in.RatePerMinute)
	set(&s.TelegramChat, in.TelegramChat)
	set(&s.AnnounceChannel, in.AnnounceChannel)
	set(&s.AIModel, in.AIModel)
	set(&s.AIPerDay, in.AIPerDay)
	set(&s.BackupEvery, in.BackupEvery)
	set(&s.AlertsOff, in.AlertsOff)
	set(&s.Timezone, in.Timezone)
	set(&s.APIDomain, in.APIDomain)
	// On the API domain there is no UI: saving your own would shut you out.
	if in.APIDomain != nil && strings.EqualFold(strings.TrimSpace(*in.APIDomain), p.host(r)) && p.host(r) != "" {
		p.fail(w, r, 422, "VALIDATION_FAILED", "You are using that domain now. The API domain has no UI, so give it another name.", false)
		return
	}
	set(&s.TrustProxy, in.TrustProxy)
	set(&s.Blocked, in.Blocked)
	if t := in.TelegramToken; t != nil && *t != "" && !botToken.MatchString(*t) {
		p.fail(w, r, 422, "VALIDATION_FAILED", "A bot token looks like 123456:ABC-def, as BotFather gives it.", false)
		return
	}
	if k := in.GeminiKey; k != nil && *k != "" && !geminiKeyPattern.MatchString(*k) {
		p.fail(w, r, 422, "VALIDATION_FAILED", "That does not look like an API key. Copy it from Google AI Studio.", false)
		return
	}
	if pass := in.BackupPassphrase; pass != nil && *pass != "" && len(*pass) < 12 {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Use a backup passphrase of at least 12 characters.", false)
		return
	}
	// Refuse a block list that would shut out the one saving it.
	if in.Blocked != nil || in.TrustProxy != nil {
		trial := s
		if a, ok := p.addressUnder(r, trial.TrustProxy); ok && !a.IsLoopback() && inList(a, trial.Blocked) {
			p.fail(w, r, 422, "VALIDATION_FAILED", "That list contains your own address, "+a.String()+".", false)
			return
		}
	}
	if err := p.Defs.SetSettings(s); err != nil {
		p.tableFailed(w, r, err)
		return
	}
	for name, value := range map[string]*string{telegramToken: in.TelegramToken, backupPassphrase: in.BackupPassphrase, geminiKey: in.GeminiKey} {
		if value != nil {
			if err := p.Defs.SetNamedSecret(name, *value); err != nil {
				p.failed(w, r, err)
				return
			}
		}
	}
	writeJSON(w, 200, envelope{Data: p.Defs.Settings()})
}

var botToken = regexp.MustCompile(`^[0-9]{3,20}:[A-Za-z0-9_-]{10,100}$`)

func set[T any](to, from *T) {
	if from != nil {
		*to = *from
	}
}

// backup streams a .tar.gz of the database and the definition files. It holds
// secrets: it is as sensitive as the owner key. To restore, stop Sethu and
// unpack it where the database lives.
func (p *Platform) backup(w http.ResponseWriter, r *http.Request) {
	name := "sethu-backup-" + time.Now().UTC().Format("20060102-1504") + ".tar.gz"
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	if err := p.writeBackup(w); err != nil {
		p.Log.Error("backup", "err", err)
	}
}

// backupNow sends a backup to Telegram at once, to see that it works.
func (p *Platform) backupNow(w http.ResponseWriter, r *http.Request) {
	result, err := p.sendBackup(r.Context())
	p.noteBackup(result, err)
	if err != nil {
		p.fail(w, r, 502, "TELEGRAM_FAILED", err.Error(), true)
		return
	}
	writeJSON(w, 200, envelope{Data: map[string]string{"result": result}})
}

// testTelegram sends to the server's chat, or to a project's.
func (p *Platform) testTelegram(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := p.Projects.Get(name); name != "" && !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	if err := p.sendMessage(r.Context(), name, "Sethu: Telegram is working."); err != nil {
		p.fail(w, r, 502, "TELEGRAM_FAILED", err.Error(), true)
		return
	}
	writeJSON(w, 200, envelope{Data: map[string]string{"result": "sent"}})
}

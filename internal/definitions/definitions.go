// Package definitions keeps webhooks, cron jobs and settings in a JSON file
// the UI writes, and their secrets in a second, private one. Changes apply
// at once, without a restart.
package definitions

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/jsonfile"
	"github.com/Eganathan/sethu/internal/projects"
	"github.com/Eganathan/sethu/internal/tables"
)

const DefaultEventDays = 7

var (
	ErrExists   = errors.New("that name is already used")
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid")
)

type file struct {
	Webhooks  []config.Endpoint `json:"webhooks"`
	Jobs      []config.Job      `json:"jobs"`
	EventDays int               `json:"event_days"` // 0 keeps events for ever
	Tables    []tables.Table    `json:"tables"`
	// Sign-in, browsers and limits. Zero limits use the built-in ones.
	FirebaseProject string   `json:"firebase_project,omitempty"`
	AllowedSites    []string `json:"allowed_sites,omitempty"`
	StoreMB         int      `json:"store_mb,omitempty"`
	RatePerMinute   int      `json:"rate_per_minute,omitempty"`
	TelegramChat    string   `json:"telegram_chat,omitempty"`
	TelegramUser    string   `json:"telegram_user,omitempty"` // whose commands are answered
	AnnounceChannel string   `json:"announce_channel,omitempty"`
	BackupEvery     string   `json:"backup_every,omitempty"` // "", "weekly" or "monthly"
	AlertsOff       bool     `json:"alerts_off,omitempty"`
	// TrustProxy takes the caller's address from the proxy's X-Forwarded-For.
	TrustProxy bool     `json:"trust_proxy,omitempty"`
	Blocked    []string `json:"blocked,omitempty"`     // addresses and ranges refused
	Timezone   string   `json:"timezone,omitempty"`    // for new schedules and messages
	APIDomain  string   `json:"api_domain,omitempty"`  // serves short data addresses only
	AIModel    string   `json:"ai_model,omitempty"`    // "" uses the built-in one
	AIPerDay   int      `json:"ai_per_day,omitempty"`  // 0 uses the built-in limit
	SmritiRepo string   `json:"smriti_repo,omitempty"` // where memory is kept
}

type Store struct {
	mu      sync.Mutex
	dir     string
	data    file
	secrets map[string]string // webhook name -> secret
	changed chan struct{}
}

func (s *Store) definitionsPath() string { return filepath.Join(s.dir, "definitions.json") }
func (s *Store) secretsPath() string     { return filepath.Join(s.dir, "secrets.json") }

// Open reads the files in dir. The first time, what the config file declares
// is copied in; after that these files are the truth.
func Open(dir string, seed config.Config) (*Store, error) {
	s := &Store{dir: dir, secrets: map[string]string{}, changed: make(chan struct{}, 1),
		data: file{EventDays: DefaultEventDays}}
	found, err := jsonfile.Read(s.definitionsPath(), &s.data)
	if err != nil {
		return nil, err
	}
	if _, err := jsonfile.Read(s.secretsPath(), &s.secrets); err != nil {
		return nil, err
	}
	if !found {
		s.data.FirebaseProject = seed.FirebaseProject
		s.data.Webhooks = slices.Clone(seed.Endpoints)
		s.data.Jobs = slices.Clone(seed.Jobs)
		err = jsonfile.Write(s.definitionsPath(), s.data)
	}
	return s, err
}

// Changed signals that jobs were edited, so the scheduler can look again.
func (s *Store) Changed() <-chan struct{} { return s.changed }

func (s *Store) Webhooks() []config.Endpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.data.Webhooks)
}

func (s *Store) Webhook(name string) (config.Endpoint, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.webhook(name); i >= 0 {
		return s.data.Webhooks[i], true
	}
	return config.Endpoint{}, false
}

func (s *Store) Jobs() []config.Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.data.Jobs)
}

func (s *Store) Job(id string) (config.Job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.job(id); i >= 0 {
		return s.data.Jobs[i], true
	}
	return config.Job{}, false
}

func (s *Store) webhook(name string) int {
	return slices.IndexFunc(s.data.Webhooks, func(e config.Endpoint) bool { return e.Name == name })
}

func (s *Store) job(id string) int {
	return slices.IndexFunc(s.data.Jobs, func(j config.Job) bool { return j.ID == id })
}

func checkHandler(handler, callback string) error {
	switch handler {
	case "log", "telegram", "report", "script":
		return nil
	case "http_callback", "check":
		u, err := url.Parse(callback)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%w: a callback needs a full http or https address", ErrInvalid)
		}
		return nil
	}
	return fmt.Errorf("%w: handler must be log, http_callback or telegram", ErrInvalid)
}

// PutWebhook adds (create) or replaces a webhook.
func (s *Store) PutWebhook(e config.Endpoint, create bool) error {
	if e.Chat != "" && !projects.ValidChat(e.Chat) {
		return fmt.Errorf("%w: %v", ErrInvalid, projects.ErrChat)
	}
	if !projects.ValidName(e.Name) && create {
		return fmt.Errorf("%w: %v", ErrInvalid, projects.ErrName)
	}
	if !slices.Contains([]string{"signature", "telegram", "address", "none"}, e.VerifyMode()) {
		return fmt.Errorf("%w: verify must be signature, telegram or address", ErrInvalid)
	}
	if e.Handler == "report" || e.Handler == "check" {
		return fmt.Errorf("%w: reports and page checks are things a cron job does", ErrInvalid)
	}
	if err := checkHandler(e.Handler, e.CallbackURL); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.webhook(e.Name)
	next := s.data
	next.Webhooks = slices.Clone(s.data.Webhooks)
	switch {
	case create && i >= 0:
		return ErrExists
	case create:
		next.Webhooks = append(next.Webhooks, e)
	case i < 0:
		return ErrNotFound
	default:
		next.Webhooks[i] = e
	}
	return s.save(next)
}

func (s *Store) DeleteWebhook(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.webhook(name)
	if i < 0 {
		return ErrNotFound
	}
	next := s.data
	next.Webhooks = slices.Delete(slices.Clone(s.data.Webhooks), i, i+1)
	if err := s.save(next); err != nil {
		return err
	}
	return s.forget(name)
}

// PutJob adds (create) or replaces a job. The caller checks the schedule.
func (s *Store) PutJob(j config.Job, create bool) error {
	if j.Chat != "" && !projects.ValidChat(j.Chat) {
		return fmt.Errorf("%w: %v", ErrInvalid, projects.ErrChat)
	}
	if !projects.ValidName(j.ID) && create {
		return fmt.Errorf("%w: %v", ErrInvalid, projects.ErrName)
	}
	if j.Period != "" && j.Period != "day" && j.Period != "week" && j.Period != "month" {
		return fmt.Errorf("%w: a report covers a day, week or month", ErrInvalid)
	}
	if j.MaxSeconds < 0 || j.MaxSeconds > 60 || len(j.Expect) > 200 {
		return fmt.Errorf("%w: a check waits at most 60 seconds, for at most 200 characters of text", ErrInvalid)
	}
	if j.MissedRun != "skip" && j.MissedRun != "catch_up" {
		return fmt.Errorf("%w: missed_run must be skip or catch_up", ErrInvalid)
	}
	if err := checkHandler(j.Handler, j.CallbackURL); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.job(j.ID)
	next := s.data
	next.Jobs = slices.Clone(s.data.Jobs)
	switch {
	case create && i >= 0:
		return ErrExists
	case create:
		next.Jobs = append(next.Jobs, j)
	case i < 0:
		return ErrNotFound
	default:
		next.Jobs[i] = j
	}
	return s.save(next)
}

func (s *Store) DeleteJob(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.job(id)
	if i < 0 {
		return ErrNotFound
	}
	next := s.data
	next.Jobs = slices.Delete(slices.Clone(s.data.Jobs), i, i+1)
	return s.save(next)
}

// DeleteProject removes a project's webhooks, jobs and secrets.
func (s *Store) DeleteProject(project string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var gone []string
	next := s.data
	next.Webhooks = slices.DeleteFunc(slices.Clone(s.data.Webhooks), func(e config.Endpoint) bool {
		if e.Project == project {
			gone = append(gone, e.Name)
		}
		return e.Project == project
	})
	next.Jobs = slices.DeleteFunc(slices.Clone(s.data.Jobs), func(j config.Job) bool { return j.Project == project })
	next.Tables = slices.DeleteFunc(slices.Clone(s.data.Tables), func(t tables.Table) bool { return t.Project == project })
	if err := s.save(next); err != nil {
		return err
	}
	for _, name := range gone {
		if err := s.forget(name); err != nil {
			return err
		}
	}
	return nil
}

// Secret is the stored secret of a webhook; "" if it has none.
func (s *Store) Secret(webhook string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.secrets[strings.ToLower(webhook)]
}

func (s *Store) SetSecret(webhook, secret string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secrets[strings.ToLower(webhook)] = secret
	return jsonfile.Write(s.secretsPath(), s.secrets)
}

// SetNamedSecret stores or, with "", removes a secret that is not a webhook's.
func (s *Store) SetNamedSecret(name, value string) error {
	if value != "" {
		return s.SetSecret(name, value)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.forget(name)
}

func (s *Store) forget(webhook string) error {
	delete(s.secrets, strings.ToLower(webhook))
	return jsonfile.Write(s.secretsPath(), s.secrets)
}

// Settings are the choices the owner makes for the whole server.
type Settings struct {
	EventDays       int      `json:"event_days"`
	FirebaseProject string   `json:"firebase_project"`
	AllowedSites    []string `json:"allowed_sites"`
	StoreMB         int      `json:"store_mb"`        // 0: the built-in limit
	RatePerMinute   int      `json:"rate_per_minute"` // 0: the built-in limit
	TelegramChat    string   `json:"telegram_chat"`
	TelegramUser    string   `json:"telegram_user"`
	AnnounceChannel string   `json:"announce_channel"`
	BackupEvery     string   `json:"backup_every"`
	AlertsOff       bool     `json:"alerts_off"`
	TrustProxy      bool     `json:"trust_proxy"`
	Blocked         []string `json:"blocked"`
	Timezone        string   `json:"timezone"`
	APIDomain       string   `json:"api_domain"`
	AIModel         string   `json:"ai_model"`
	AIPerDay        int      `json:"ai_per_day"`
	SmritiRepo      string   `json:"smriti_repo"`
}

func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Settings{EventDays: s.data.EventDays, FirebaseProject: s.data.FirebaseProject,
		AllowedSites: append([]string{}, s.data.AllowedSites...), StoreMB: s.data.StoreMB, RatePerMinute: s.data.RatePerMinute,
		TelegramChat: s.data.TelegramChat, TelegramUser: s.data.TelegramUser, AnnounceChannel: s.data.AnnounceChannel, BackupEvery: s.data.BackupEvery, AlertsOff: s.data.AlertsOff, TrustProxy: s.data.TrustProxy,
		Blocked: append([]string{}, s.data.Blocked...), Timezone: s.data.Timezone, APIDomain: s.data.APIDomain,
		AIModel: s.data.AIModel, AIPerDay: s.data.AIPerDay, SmritiRepo: s.data.SmritiRepo}
}

var (
	channelPattern  = regexp.MustCompile(`^(@[A-Za-z][A-Za-z0-9_]{4,31}|-100[0-9]{5,20})$`)
	modelPattern    = regexp.MustCompile(`^[a-z0-9.-]{3,60}$`)
	firebasePattern = regexp.MustCompile(`^[a-z0-9-]{4,40}$`)
	domainPattern   = regexp.MustCompile(`^([a-z0-9-]{1,63}\.)+[a-z]{2,63}$`)
	sitePattern     = regexp.MustCompile(`^(https?://)?(\*\.)?[a-z0-9.-]+(:[0-9]{1,5})?$`)
)

func (s *Store) SetSettings(in Settings) error {
	switch {
	case in.AnnounceChannel != "" && !channelPattern.MatchString(in.AnnounceChannel):
		return fmt.Errorf("%w: a channel is @name, or its number starting -100", ErrInvalid)
	case in.AIModel != "" && !modelPattern.MatchString(in.AIModel):
		return fmt.Errorf("%w: a model name is small letters, digits, . and -", ErrInvalid)
	case in.AIPerDay < 0 || in.AIPerDay > 10_000:
		return fmt.Errorf("%w: model calls a day are 1 to 10000, or 0 for the default", ErrInvalid)
	case in.EventDays < 0 || in.EventDays > 3650:
		return fmt.Errorf("%w: keep events for 0 (always) to 3650 days", ErrInvalid)
	case in.FirebaseProject != "" && !firebasePattern.MatchString(in.FirebaseProject):
		return fmt.Errorf("%w: a Firebase project ID is small letters, digits and -", ErrInvalid)
	case in.StoreMB < 0 || in.StoreMB > 100_000:
		return fmt.Errorf("%w: a project's store is 1 to 100000 MB, or 0 for the default", ErrInvalid)
	case in.RatePerMinute < 0 || in.RatePerMinute > 100_000:
		return fmt.Errorf("%w: requests per minute are 1 to 100000, or 0 for the default", ErrInvalid)
	}
	if in.TelegramChat != "" && !projects.ValidChat(in.TelegramChat) {
		return fmt.Errorf("%w: %v", ErrInvalid, projects.ErrChat)
	}
	if in.BackupEvery != "" && in.BackupEvery != "weekly" && in.BackupEvery != "monthly" {
		return fmt.Errorf("%w: backups are weekly, monthly or off", ErrInvalid)
	}
	if in.Timezone != "" {
		if _, err := time.LoadLocation(in.Timezone); err != nil || in.Timezone == "Local" {
			return fmt.Errorf("%w: unknown time zone %q", ErrInvalid, in.Timezone)
		}
	}
	in.APIDomain = strings.ToLower(strings.TrimSpace(in.APIDomain))
	if in.APIDomain != "" && !domainPattern.MatchString(in.APIDomain) {
		return fmt.Errorf("%w: write the API domain as a name such as api.example.com", ErrInvalid)
	}
	blocked := []string{}
	for _, entry := range in.Blocked {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		_, prefixErr := netip.ParsePrefix(entry)
		if _, err := netip.ParseAddr(entry); err != nil && prefixErr != nil {
			return fmt.Errorf("%w: %q is not an IP address or a range such as 203.0.113.0/24", ErrInvalid, entry)
		}
		blocked = append(blocked, entry)
	}
	sites := []string{}
	for _, site := range in.AllowedSites {
		site = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(site), "/"))
		if site == "" {
			continue
		}
		if !sitePattern.MatchString(site) {
			return fmt.Errorf("%w: %q: write a site as example.com, *.example.com or http://localhost:3000", ErrInvalid, site)
		}
		sites = append(sites, site)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.data
	next.EventDays, next.FirebaseProject, next.AllowedSites = in.EventDays, in.FirebaseProject, sites
	next.StoreMB, next.RatePerMinute = in.StoreMB, in.RatePerMinute
	next.TelegramChat, next.BackupEvery, next.AlertsOff = in.TelegramChat, in.BackupEvery, in.AlertsOff
	next.TrustProxy, next.Blocked, next.Timezone = in.TrustProxy, blocked, in.Timezone
	next.TelegramUser, next.APIDomain = in.TelegramUser, in.APIDomain
	next.AnnounceChannel = in.AnnounceChannel
	next.AIModel, next.AIPerDay = in.AIModel, in.AIPerDay
	next.SmritiRepo = in.SmritiRepo
	return s.save(next)
}

// --- tables ---

func (s *Store) table(project, name string) int {
	return slices.IndexFunc(s.data.Tables, func(t tables.Table) bool { return t.Project == project && t.Name == name })
}

// Tables lists a project's tables, or all of them for "".
func (s *Store) Tables(project string) []tables.Table {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []tables.Table{}
	for _, t := range s.data.Tables {
		if project == "" || t.Project == project {
			out = append(out, t)
		}
	}
	return out
}

func (s *Store) Table(project, name string) (tables.Table, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.table(project, name); i >= 0 {
		return s.data.Tables[i], true
	}
	return tables.Table{}, false
}

// PutTable adds (create) or replaces a table.
func (s *Store) PutTable(t tables.Table, create bool) error {
	if !tables.ValidName(t.Name) && create {
		return fmt.Errorf("%w: a table name is small letters, digits, _ and -, starting with a letter", ErrInvalid)
	}
	if !slices.Contains([]string{tables.Private, tables.Personal, tables.Shared, tables.Public}, t.Access) {
		return fmt.Errorf("%w: access must be private, personal, shared or public", ErrInvalid)
	}
	if err := tables.CheckFields(t.Draft); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.table(t.Project, t.Name)
	next := s.data
	next.Tables = slices.Clone(s.data.Tables)
	switch {
	case create && i >= 0:
		return ErrExists
	case create:
		next.Tables = append(next.Tables, t)
	case i < 0:
		return ErrNotFound
	default:
		next.Tables[i] = t
	}
	return s.save(next)
}

func (s *Store) DeleteTable(project, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.table(project, name)
	if i < 0 {
		return ErrNotFound
	}
	next := s.data
	next.Tables = slices.Delete(slices.Clone(s.data.Tables), i, i+1)
	return s.save(next)
}

func (s *Store) save(next file) error {
	if err := jsonfile.Write(s.definitionsPath(), next); err != nil {
		return err
	}
	s.data = next
	select {
	case s.changed <- struct{}{}:
	default:
	}
	return nil
}

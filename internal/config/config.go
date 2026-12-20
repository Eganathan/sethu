// Package config loads platform configuration from a JSON file in git
// (definitions are files, never code) with environment overrides.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
)

// Endpoint declares one webhook receiver.
type Endpoint struct {
	Name        string `json:"name"`
	Project     string `json:"project"`
	SecretEnv   string `json:"secret_env,omitempty"` // env var holding HMAC secret; never the secret itself
	Handler     string `json:"handler"`              // "log" or "http_callback"
	CallbackURL string `json:"callback_url,omitempty"`
}

// Job declares one cron job. Schedule is a 5-field cron expression (UTC).
type Job struct {
	ID          string `json:"id"`
	Project     string `json:"project"`
	Schedule    string `json:"schedule"`
	MissedRun   string `json:"missed_run"` // "skip" or "catch_up"
	Handler     string `json:"handler"`
	CallbackURL string `json:"callback_url,omitempty"`
}

// Identity maps an external-auth subject (e.g. Firebase UID) to scopes.
// Roles claimed by the provider are ignored (REST spec R-37); scopes live here.
type Identity struct {
	Subject string   `json:"subject"`
	Scopes  []string `json:"scopes"` // e.g. "events.read", "jobs.run", "ops.read"
}

type Config struct {
	Addr        string `json:"addr"`         // default 127.0.0.1:3000 (TLS terminated in front)
	DBPath      string `json:"db_path"`      // default nocoderest-lite.db
	Workers     int    `json:"workers"`      // bounded parallelism, default 2
	MaxAttempts int    `json:"max_attempts"` // default 5, then dead-letter
	// FirebaseProject enables Firebase ID-token verification when set.
	FirebaseProject string     `json:"firebase_project,omitempty"`
	Endpoints       []Endpoint `json:"endpoints"`
	Jobs            []Job      `json:"jobs"`
	Identities      []Identity `json:"identities,omitempty"`
}

func Default() Config {
	return Config{Addr: "127.0.0.1:3000", DBPath: "nocoderest-lite.db", Workers: 2, MaxAttempts: 5}
}

// Load reads path if given, then applies NRL_* environment overrides.
func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return cfg, err
		}
		if err := json.Unmarshal(b, &cfg); err != nil {
			return cfg, fmt.Errorf("config %s: %w", path, err)
		}
	}
	if v := os.Getenv("NRL_ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := os.Getenv("NRL_DB"); v != "" {
		cfg.DBPath = v
	}
	if v := os.Getenv("NRL_FIREBASE_PROJECT"); v != "" {
		cfg.FirebaseProject = v
	}
	if v := os.Getenv("NRL_WORKERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 16 {
			return cfg, fmt.Errorf("NRL_WORKERS must be 1..16")
		}
		cfg.Workers = n
	}
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	seen := map[string]bool{}
	for _, e := range c.Endpoints {
		if e.Name == "" || e.Project == "" || seen["hook/"+e.Name] {
			return fmt.Errorf("endpoint %q: name and project required, names unique", e.Name)
		}
		seen["hook/"+e.Name] = true
		if e.Handler != "log" && e.Handler != "http_callback" {
			return fmt.Errorf("endpoint %q: handler must be log or http_callback", e.Name)
		}
	}
	for _, j := range c.Jobs {
		if j.ID == "" || j.Schedule == "" || seen["job/"+j.ID] {
			return fmt.Errorf("job %q: id and schedule required, ids unique", j.ID)
		}
		seen["job/"+j.ID] = true
		if j.MissedRun != "skip" && j.MissedRun != "catch_up" {
			return fmt.Errorf("job %q: missed_run must be skip or catch_up", j.ID)
		}
	}
	return nil
}

func (c Config) Endpoint(name string) (Endpoint, bool) {
	for _, e := range c.Endpoints {
		if e.Name == name {
			return e, true
		}
	}
	return Endpoint{}, false
}

func (c Config) Job(id string) (Job, bool) {
	for _, j := range c.Jobs {
		if j.ID == id {
			return j, true
		}
	}
	return Job{}, false
}

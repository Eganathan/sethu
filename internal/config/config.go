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
	Name      string `json:"name"`
	Project   string `json:"project"`
	SecretEnv string `json:"secret_env,omitempty"` // env var holding HMAC secret; never the secret itself
	Handler   string `json:"handler"`              // "log" or "http_callback"
	// AllowUnsigned accepts deliveries with no signature. Anyone who knows the
	// address can then write events: local testing only.
	AllowUnsigned bool `json:"allow_unsigned,omitempty"`
	// Verify is how the sender proves itself: "signature", "telegram",
	// "address" or "none". Empty means signature, or none with allow_unsigned.
	Verify string `json:"verify,omitempty"`
	// OnlyField, if set, is a payload field (such as "action") that must hold
	// OnlyValue for anything to be done; with no value it must just be there.
	OnlyField   string `json:"only_field,omitempty"`
	OnlyValue   string `json:"only_value,omitempty"`
	Script      string `json:"script,omitempty"`      // for the script handler
	SendOutput  bool   `json:"send_output,omitempty"` // and whether to report it
	Chat        string `json:"chat,omitempty"`        // its own Telegram chat or chat:topic
	CallbackURL string `json:"callback_url,omitempty"`
	Message     string `json:"message,omitempty"` // for the telegram handler
}

// Job declares one cron job. Schedule is a 5-field cron expression (UTC).
type Job struct {
	ID          string `json:"id"`
	Project     string `json:"project"`
	Schedule    string `json:"schedule"`
	MissedRun   string `json:"missed_run"` // "skip" or "catch_up"
	Handler     string `json:"handler"`
	CallbackURL string `json:"callback_url,omitempty"`
	Message     string `json:"message,omitempty"` // for the telegram handler
	Paused      bool   `json:"paused,omitempty"`
	Timezone    string `json:"timezone,omitempty"`    // the schedule\'s zone; "" is UTC
	Period      string `json:"period,omitempty"`      // for the report handler: day, week or month
	Expect      string `json:"expect,omitempty"`      // for the check handler: text the page must have
	MaxSeconds  int    `json:"max_seconds,omitempty"` // and how slow it may be
	Script      string `json:"script,omitempty"`      // for the script handler
	SendOutput  bool   `json:"send_output,omitempty"` // send what it prints to Telegram
	Chat        string `json:"chat,omitempty"`        // its own Telegram chat or chat:topic
}

// VerifyMode is Verify with its default filled in.
func (e Endpoint) VerifyMode() string {
	switch {
	case e.Verify != "":
		return e.Verify
	case e.AllowUnsigned:
		return "none"
	}
	return "signature"
}

// Identity maps an external-auth subject (e.g. Firebase UID) to scopes.
// Roles claimed by the provider are ignored; scopes live here.
type Identity struct {
	Subject string   `json:"subject"`
	Scopes  []string `json:"scopes"` // e.g. "events.read", "jobs.run", "ops.read"
}

type Config struct {
	Addr    string `json:"addr"`             // default 127.0.0.1:3000 (TLS terminated in front)
	DBPath  string `json:"db_path"`          // default sethu.db
	Workers int    `json:"workers"`          // bounded parallelism, default 2
	UIDir   string `json:"ui_dir,omitempty"` // built UI, served at /ui/; empty for none
	// ScriptsDir holds the scripts jobs and webhooks can run; beside the
	// database by default. ScriptEditing lets the UI write them: off unless the
	// server's owner turns it on here.
	ScriptsDir    string `json:"scripts_dir,omitempty"`
	ScriptEditing bool   `json:"allow_script_editing,omitempty"`
	MaxAttempts   int    `json:"max_attempts"` // default 5, then dead-letter
	// FirebaseProject enables Firebase ID-token verification when set.
	FirebaseProject string     `json:"firebase_project,omitempty"`
	Endpoints       []Endpoint `json:"endpoints"`
	Jobs            []Job      `json:"jobs"`
	Identities      []Identity `json:"identities,omitempty"`
}

func Default() Config {
	return Config{Addr: "127.0.0.1:3000", DBPath: "sethu.db", Workers: 2, MaxAttempts: 5}
}

// Load reads path if given, then applies SETHU_* environment overrides.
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
	if v := os.Getenv("SETHU_ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := os.Getenv("SETHU_UI_DIR"); v != "" {
		cfg.UIDir = v
	}
	if v := os.Getenv("SETHU_SCRIPTS_DIR"); v != "" {
		cfg.ScriptsDir = v
	}
	if os.Getenv("SETHU_SCRIPT_EDITING") == "1" {
		cfg.ScriptEditing = true
	}
	if v := os.Getenv("SETHU_DB"); v != "" {
		cfg.DBPath = v
	}
	if v := os.Getenv("SETHU_FIREBASE_PROJECT"); v != "" {
		cfg.FirebaseProject = v
	}
	if v := os.Getenv("SETHU_WORKERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 16 {
			return cfg, fmt.Errorf("SETHU_WORKERS must be 1..16")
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
		if e.Handler != "log" && e.Handler != "http_callback" && e.Handler != "telegram" {
			return fmt.Errorf("endpoint %q: handler must be log, http_callback or telegram", e.Name)
		}
		if e.SecretEnv == "" && !e.AllowUnsigned {
			return fmt.Errorf("endpoint %q: set secret_env (or allow_unsigned for local testing)", e.Name)
		}
		if e.Handler == "http_callback" && e.CallbackURL == "" {
			return fmt.Errorf("endpoint %q: http_callback needs callback_url", e.Name)
		}
	}
	for _, j := range c.Jobs {
		if j.ID == "" || j.Project == "" || j.Schedule == "" || seen["job/"+j.ID] {
			return fmt.Errorf("job %q: id, project and schedule required, ids unique", j.ID)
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

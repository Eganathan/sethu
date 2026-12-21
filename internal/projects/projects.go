// Package projects keeps the list of projects in a plain JSON file, so it can
// be read, backed up and moved without this program.
package projects

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Eganathan/sethu/internal/jsonfile"
)

type Project struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	CreatedAt   string `json:"created_at"`
	// TelegramChat is this project's chat, or "chat:topic"; "" uses the server's.
	TelegramChat string `json:"telegram_chat,omitempty"`
}

var (
	ErrName     = errors.New("name must be 2 to 40 characters: a letter, then small letters, digits or -")
	ErrLong     = errors.New("description is at most 240 characters")
	ErrExists   = errors.New("a project with that name exists")
	ErrReserved = errors.New("that name is used by Sethu itself")
	ErrChat     = errors.New("a Telegram chat is a number or @channel, with :topic for a topic")
	ErrNotFound = errors.New("no such project")
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,39}$`)

// Reserved names would collide with the platform's own addresses.
var reserved = []string{"projects", "events", "jobs", "metrics", "me", "cron", "system", "settings", "backup", "owner", "telegram", "scripts",
	"api", "ui", "hooks", "healthz"}

// IsReserved reports a name that belongs to Sethu's own addresses.
func IsReserved(name string) bool { return slices.Contains(reserved, name) }

// ValidName is the rule for the names of projects, webhooks and jobs.
func ValidName(name string) bool { return namePattern.MatchString(name) }

type Store struct {
	mu    sync.Mutex
	path  string
	items []Project
}

// Open reads path; a missing file is an empty list.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	_, err := jsonfile.Read(path, &s.items)
	return s, err
}

func (s *Store) List() []Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Project{}, s.items...)
}

func (s *Store) Get(name string) (Project, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.index(name); i >= 0 {
		return s.items[i], true
	}
	return Project{}, false
}

func (s *Store) Create(name, description string) (Project, error) {
	description = strings.TrimSpace(description)
	if !namePattern.MatchString(name) {
		return Project{}, ErrName
	}
	if slices.Contains(reserved, name) {
		return Project{}, ErrReserved
	}
	if len([]rune(description)) > 240 {
		return Project{}, ErrLong
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index(name) >= 0 {
		return Project{}, ErrExists
	}
	p := Project{Name: name, Description: description, CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	return p, s.save(append(slices.Clone(s.items), p))
}

var chatPattern = regexp.MustCompile(`^(-?[0-9]{3,20}|@[A-Za-z0-9_]{4,40})(:[0-9]{1,10})?$`)

// ValidChat reports whether s names a Telegram chat, or a topic in one.
func ValidChat(s string) bool { return chatPattern.MatchString(s) }

// Update changes a project's description and chat.
func (s *Store) Update(name, description, chat string) (Project, error) {
	description, chat = strings.TrimSpace(description), strings.TrimSpace(chat)
	if len([]rune(description)) > 240 {
		return Project{}, ErrLong
	}
	if chat != "" && !ValidChat(chat) {
		return Project{}, ErrChat
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(name)
	if i < 0 {
		return Project{}, ErrNotFound
	}
	items := slices.Clone(s.items)
	items[i].Description, items[i].TelegramChat = description, chat
	p := items[i]
	return p, s.save(items)
}

// Adopt adds a project named by the config file, whatever its spelling.
func (s *Store) Adopt(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index(name) >= 0 {
		return nil
	}
	return s.save(append(slices.Clone(s.items), Project{Name: name, CreatedAt: time.Now().UTC().Format(time.RFC3339)}))
}

func (s *Store) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(name)
	if i < 0 {
		return ErrNotFound
	}
	return s.save(slices.Delete(slices.Clone(s.items), i, i+1))
}

func (s *Store) index(name string) int {
	return slices.IndexFunc(s.items, func(p Project) bool { return p.Name == name })
}

func (s *Store) save(items []Project) error {
	slices.SortFunc(items, func(a, b Project) int { return strings.Compare(a.Name, b.Name) })
	if err := jsonfile.Write(s.path, items); err != nil {
		return err
	}
	s.items = items
	return nil
}

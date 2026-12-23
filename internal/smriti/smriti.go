// Package smriti keeps memory entries as plain JSON files in a private GitHub
// repository. The repository is the data; what is held here is a short cache.
package smriti

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Entry is one thing remembered.
type Entry struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Text       string    `json:"text"`
	Said       string    `json:"said,omitempty"`
	Basis      string    `json:"basis"`
	By         string    `json:"by"`
	State      string    `json:"state"`
	Replaces   string    `json:"replaces,omitempty"`
	CheckAfter string    `json:"check_after,omitempty"`
	Project    string    `json:"project,omitempty"`
	Keep       bool      `json:"keep,omitempty"`
	Issue      int       `json:"issue,omitempty"`
	Replies    []Reply   `json:"replies,omitempty"`
	Created    time.Time `json:"created_at"`
	Updated    time.Time `json:"updated_at"`
}

// Reply is what the owner said back.
type Reply struct {
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// Summary is where one project stands.
type Summary struct {
	Name    string    `json:"name"`
	Summary string    `json:"summary"`
	By      string    `json:"by"`
	Updated time.Time `json:"updated_at"`
}

// Kinds are the entry kinds; each is one file.
var Kinds = []string{"preference", "goal", "todo", "feedback", "note"}

// File is where a kind is kept.
func File(kind string) string {
	if kind == "feedback" {
		return "feedback.json"
	}
	return kind + "s.json"
}

// ProjectsFile holds the project summaries.
const ProjectsFile = "projects.json"

const (
	fileMost = 900 << 10 // GitHub returns no content past 1 MB
	fresh    = time.Minute
)

var (
	ErrFull     = errors.New("that file is full: delete old entries first")
	errConflict = errors.New("changed meanwhile")
)

// Repo is the repository to use; it is asked for on every call so that a
// changed token or name takes effect at once.
type Repo struct {
	API, Name, Token string
	Client           *http.Client
}

type cached struct {
	data []byte
	sha  string
	at   time.Time
}

// Files reads and writes the repository's files, one writer at a time.
type Files struct {
	mu    sync.Mutex
	repo  string
	cache map[string]cached
}

func (r Repo) do(ctx context.Context, method, path string, body, out any) (int, error) {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		send = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(r.API, "/")+"/repos/"+r.Name+path, send)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+r.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := r.Client.Do(req)
	if err != nil {
		return 0, errors.New("GitHub could not be reached")
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return res.StatusCode, fmt.Errorf("GitHub answered %d", res.StatusCode)
	}
	if out == nil {
		return res.StatusCode, nil
	}
	return res.StatusCode, json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

// Check says whether the repository is private and can be written.
func (r Repo) Check(ctx context.Context) error {
	var got struct {
		Private     bool `json:"private"`
		Permissions struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	if _, err := r.do(ctx, http.MethodGet, "", nil, &got); err != nil {
		return fmt.Errorf("the repository could not be opened with that token: %w", err)
	}
	if !got.Private {
		return errors.New("that repository is public; memory is only kept in a private one")
	}
	if !got.Permissions.Push {
		return errors.New("the token cannot write to that repository")
	}
	return nil
}

func (f *Files) fetch(ctx context.Context, r Repo, name string) (cached, error) {
	var got struct {
		Content string `json:"content"`
		SHA     string `json:"sha"`
	}
	status, err := r.do(ctx, http.MethodGet, "/contents/"+name, nil, &got)
	c := cached{at: time.Now()}
	switch {
	case status == http.StatusNotFound:
	case err != nil:
		return c, err
	default:
		if c.data, err = base64.StdEncoding.DecodeString(strings.ReplaceAll(got.Content, "\n", "")); err != nil {
			return c, err
		}
		c.sha = got.SHA
		if len(c.data) == 0 {
			return c, fmt.Errorf("%s is empty or too large to read", name)
		}
	}
	f.keep(r, name, c)
	return c, nil
}

func (f *Files) keep(r Repo, name string, c cached) {
	if f.cache == nil || f.repo != r.Name {
		f.repo, f.cache = r.Name, map[string]cached{}
	}
	f.cache[name] = c
}

// Read fills out, a pointer to a slice, from a file; a missing file is empty.
func (f *Files) Read(ctx context.Context, r Repo, name string, out any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.cache[name]
	if !ok || f.repo != r.Name || time.Since(c.at) > fresh {
		var err error
		if c, err = f.fetch(ctx, r, name); err != nil {
			return err
		}
	}
	return parse(name, c.data, out)
}

func parse(name string, data []byte, out any) error {
	if len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s is not valid: %w", name, err)
	}
	return nil
}

// Change reads a file, lets change alter the list, and commits the result.
// change returns false to leave the file alone. A write that fails changes
// nothing, so the caller can simply try again.
func Change[T any](ctx context.Context, f *Files, r Repo, name, message string, change func([]T) ([]T, bool, error)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for attempt := 0; ; attempt++ {
		c, err := f.fetch(ctx, r, name)
		if err != nil {
			return err
		}
		var list []T
		if err := parse(name, c.data, &list); err != nil {
			return err
		}
		list, write, err := change(list)
		if err != nil || !write {
			return err
		}
		if list == nil {
			list = []T{}
		}
		data, err := json.MarshalIndent(list, "", "  ")
		if err != nil {
			return err
		}
		if len(data) > fileMost && len(data) > len(c.data) {
			return ErrFull
		}
		err = f.put(ctx, r, name, message, append(data, '\n'), c.sha)
		if errors.Is(err, errConflict) && attempt == 0 {
			continue
		}
		return err
	}
}

func (f *Files) put(ctx context.Context, r Repo, name, message string, data []byte, sha string) error {
	body := map[string]string{"message": message, "content": base64.StdEncoding.EncodeToString(data)}
	if sha != "" {
		body["sha"] = sha
	}
	var got struct {
		Content struct {
			SHA string `json:"sha"`
		} `json:"content"`
	}
	status, err := r.do(ctx, http.MethodPut, "/contents/"+name, body, &got)
	delete(f.cache, name)
	if status == http.StatusConflict || status == http.StatusUnprocessableEntity {
		return errConflict
	}
	if err == nil {
		f.keep(r, name, cached{data: data, sha: got.Content.SHA, at: time.Now()})
	}
	return err
}

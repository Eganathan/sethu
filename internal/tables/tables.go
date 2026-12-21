// Package tables holds what a declared table is: its fields, its published
// versions, how a value is checked, and what a new version may change.
package tables

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Access is who may reach a table besides the owner and project keys.
const (
	Private  = "private"  // nobody else
	Personal = "personal" // a signed-in person, their own rows
	Public   = "public"   // anyone may read; nobody else writes
	Shared   = "shared"   // any signed-in person may read every row
)

type Field struct {
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	Required   bool            `json:"required,omitempty"`
	Unique     bool            `json:"unique,omitempty"`
	Filterable bool            `json:"filterable,omitempty"`
	Sortable   bool            `json:"sortable,omitempty"`
	Searchable bool            `json:"searchable,omitempty"`
	Choices    []string        `json:"choices,omitempty"`
	Default    json.RawMessage `json:"default,omitempty"`
	MaxLength  int             `json:"max_length,omitempty"`
}

type Version struct {
	Version     int     `json:"version"`
	Fields      []Field `json:"fields"`
	PublishedAt string  `json:"published_at"`
	Retired     bool    `json:"retired,omitempty"`
}

type Table struct {
	Project     string `json:"project"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Access      string `json:"access"`
	// NoKeys refuses project API keys, leaving sign-in (and the owner).
	NoKeys   bool      `json:"no_keys,omitempty"`
	Draft    []Field   `json:"draft"`
	Versions []Version `json:"versions"`
}

var Types = []string{"text", "integer", "decimal", "boolean", "date", "datetime", "email", "choice", "json"}

// Reserved are the names the platform gives every record.
var Reserved = []string{"id", "created_at", "updated_at", "revision", "owner"}

const (
	maxFields      = 50
	defaultText    = 10_000
	maxText        = 65_536
	maxSafeInteger = 1<<53 - 1
)

var (
	ErrInvalid     = errors.New("invalid")
	namePattern    = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	fieldPattern   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	decimalPattern = regexp.MustCompile(`^-?\d{1,30}(\.\d{1,18})?$`)
	emailPattern   = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

func ValidName(name string) bool { return namePattern.MatchString(name) }

// Latest is the newest published version.
func (t Table) Latest() (Version, bool) {
	for i := len(t.Versions) - 1; i >= 0; i-- {
		if !t.Versions[i].Retired {
			return t.Versions[i], true
		}
	}
	return Version{}, false
}

func (t Table) Version(n int) (Version, bool) {
	for _, v := range t.Versions {
		if v.Version == n {
			return v, true
		}
	}
	return Version{}, false
}

func field(fields []Field, name string) (Field, bool) {
	i := slices.IndexFunc(fields, func(f Field) bool { return f.Name == name })
	if i < 0 {
		return Field{}, false
	}
	return fields[i], true
}

// Find returns a field of a version by name.
func (v Version) Find(name string) (Field, bool) { return field(v.Fields, name) }

// CheckFields validates a draft.
func CheckFields(fields []Field) error {
	if len(fields) > maxFields {
		return fmt.Errorf("%w: at most %d fields", ErrInvalid, maxFields)
	}
	seen := map[string]bool{}
	for _, f := range fields {
		switch {
		case !fieldPattern.MatchString(f.Name):
			return fmt.Errorf("%w: field %q: small letters, digits and _, starting with a letter", ErrInvalid, f.Name)
		case slices.Contains(Reserved, f.Name):
			return fmt.Errorf("%w: field %q: Sethu sets that one itself", ErrInvalid, f.Name)
		case seen[f.Name]:
			return fmt.Errorf("%w: field %q is there twice", ErrInvalid, f.Name)
		case !slices.Contains(Types, f.Type):
			return fmt.Errorf("%w: field %q: unknown type %q", ErrInvalid, f.Name, f.Type)
		case f.Type == "choice" && len(f.Choices) == 0:
			return fmt.Errorf("%w: field %q: list its choices", ErrInvalid, f.Name)
		case f.Type == "json" && (f.Unique || f.Filterable || f.Sortable || f.Searchable):
			return fmt.Errorf("%w: field %q: a json field cannot be unique, filtered, sorted or searched", ErrInvalid, f.Name)
		case f.Searchable && !slices.Contains([]string{"text", "email", "choice"}, f.Type):
			return fmt.Errorf("%w: field %q: only text can be searched", ErrInvalid, f.Name)
		case f.MaxLength < 0 || f.MaxLength > maxText:
			return fmt.Errorf("%w: field %q: length is at most %d", ErrInvalid, f.Name, maxText)
		}
		if f.Default != nil {
			if _, err := f.Parse(f.Default); err != nil {
				return fmt.Errorf("%w: field %q: default %v", ErrInvalid, f.Name, err)
			}
		}
		seen[f.Name] = true
	}
	return nil
}

// Parse checks one JSON value against the field and returns it as stored:
// nil for null, int64, bool, string, or json.RawMessage for a json field.
func (f Field) Parse(raw json.RawMessage) (any, error) {
	if string(raw) == "null" {
		return nil, nil
	}
	if f.Type == "json" {
		return raw, nil
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, errors.New("is not valid")
	}
	switch f.Type {
	case "boolean":
		if b, ok := v.(bool); ok {
			return b, nil
		}
		return nil, errors.New("must be true or false")
	case "integer":
		if n, ok := v.(json.Number); ok {
			if i, err := n.Int64(); err == nil && math.Abs(float64(i)) <= maxSafeInteger {
				return i, nil
			}
		}
		return nil, errors.New("must be a whole number")
	}
	s, ok := v.(string)
	if !ok {
		return nil, errors.New("must be text")
	}
	return f.text(s)
}

func (f Field) text(s string) (any, error) {
	switch f.Type {
	case "decimal": // kept as text: exact numbers never travel as floats
		if !decimalPattern.MatchString(s) {
			return nil, errors.New(`must be a number written as text, such as "12.50"`)
		}
	case "date":
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			return nil, errors.New("must be a date, YYYY-MM-DD")
		}
	case "datetime":
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil, errors.New("must be a time such as 2026-12-21T09:30:00Z")
		}
		return t.UTC().Format(time.RFC3339), nil
	case "email":
		if len(s) > 254 || !emailPattern.MatchString(s) {
			return nil, errors.New("must be an email address")
		}
	case "choice":
		if !slices.Contains(f.Choices, s) {
			return nil, errors.New("must be one of: " + strings.Join(f.Choices, ", "))
		}
	default:
		limit := f.MaxLength
		if limit == 0 {
			limit = defaultText
		}
		if len([]rune(s)) > limit {
			return nil, fmt.Errorf("is longer than %d characters", limit)
		}
	}
	return s, nil
}

// Apply lays input over data (empty for a new record) for these fields, and
// reports what is wrong field by field. Absent optional values are left out.
func Apply(fields []Field, data map[string]any, input map[string]json.RawMessage) (map[string]any, map[string]string) {
	out, wrong := map[string]any{}, map[string]string{}
	for k, v := range data {
		out[k] = v
	}
	for name, raw := range input {
		f, ok := field(fields, name)
		if !ok {
			wrong[name] = "no such field"
			continue
		}
		v, err := f.Parse(raw)
		switch {
		case err != nil:
			wrong[name] = err.Error()
		case v == nil:
			delete(out, name)
		default:
			out[name] = v
		}
	}
	return out, wrong
}

// Complete fills defaults and reports required fields still missing.
func Complete(fields []Field, data map[string]any, wrong map[string]string) {
	for _, f := range fields {
		if _, ok := data[f.Name]; ok {
			continue
		}
		if f.Default != nil {
			if v, err := f.Parse(f.Default); err == nil && v != nil {
				data[f.Name] = v
				continue
			}
		}
		if f.Required && wrong[f.Name] == "" {
			wrong[f.Name] = "is required"
		}
	}
}

// Review compares the draft with what is published. Errors stop publishing;
// warnings are promises older versions make that the draft no longer keeps.
type Review struct {
	Version  int      `json:"version"`
	Changes  []string `json:"changes"`
	Warnings []string `json:"warnings"`
	Errors   []string `json:"errors"`
}

func (t Table) Review() Review {
	r := Review{Version: len(t.Versions) + 1, Changes: []string{}, Warnings: []string{}, Errors: []string{}}
	if len(t.Draft) == 0 {
		r.Errors = append(r.Errors, "Add at least one field.")
		return r
	}
	latest, published := t.Latest()
	for _, f := range t.Draft {
		old, was := latest.Find(f.Name)
		switch {
		case !was:
			r.Changes = append(r.Changes, "Adds "+f.Name)
			if published && f.Required && f.Default == nil {
				r.Errors = append(r.Errors, f.Name+" is new and required: give it a default, so older versions can still write.")
			}
		case !same(old, f):
			r.Changes = append(r.Changes, "Changes "+f.Name)
			if old.Required && !f.Required {
				r.Warnings = append(r.Warnings, f.Name+" was promised by older versions; rows may now lack it.")
			}
		}
		// A type is fixed for as long as any live version shows the field.
		for _, v := range t.Versions {
			if o, ok := v.Find(f.Name); ok && !v.Retired && o.Type != f.Type {
				r.Errors = append(r.Errors, fmt.Sprintf("%s is %s in version %d: a type cannot change. Add a new field.", f.Name, o.Type, v.Version))
				break
			}
		}
	}
	for _, old := range latest.Fields {
		if _, ok := field(t.Draft, old.Name); !ok {
			r.Changes = append(r.Changes, "Removes "+old.Name)
			r.Warnings = append(r.Warnings, old.Name+" stays visible in older versions, but the new one cannot set it.")
		}
	}
	if published && len(r.Changes) == 0 {
		r.Errors = append(r.Errors, "Nothing has changed since the last version.")
	}
	return r
}

func same(a, b Field) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

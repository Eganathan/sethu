package platform

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Eganathan/sethu/internal/definitions"
	"github.com/Eganathan/sethu/internal/store"
	"github.com/Eganathan/sethu/internal/tables"
)

func (p *Platform) listTables(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, t := range p.Defs.Tables(r.PathValue("name")) {
		n, err := p.Store.CountRecords(t.Project, t.Name)
		if err != nil {
			p.failed(w, r, err)
			return
		}
		latest, _ := t.Latest()
		out = append(out, map[string]any{"name": t.Name, "description": t.Description, "access": t.Access, "no_keys": t.NoKeys,
			"latest": latest.Version, "records": n})
	}
	writeJSON(w, 200, envelope{Data: out, Page: &pageInfo{PageSize: len(out)}})
}

// table finds the table named in the path.
func (p *Platform) table(w http.ResponseWriter, r *http.Request) (tables.Table, bool) {
	t, ok := p.Defs.Table(r.PathValue("name"), r.PathValue("table"))
	if !ok {
		p.failed(w, r, definitions.ErrNotFound)
	}
	return t, ok
}

// review is the draft against what is published, including what the rows
// already there would fail.
func (p *Platform) review(t tables.Table) (tables.Review, error) {
	rv := t.Review()
	if len(rv.Errors) > 0 || tables.CheckFields(t.Draft) != nil {
		return rv, nil
	}
	bad := map[string]int{}
	seen := map[string]map[string]bool{}
	err := p.Store.EachRecord(t.Project, t.Name, func(data map[string]json.RawMessage) {
		for _, f := range t.Draft {
			raw, ok := data[f.Name]
			if !ok {
				if f.Required && f.Default == nil {
					bad[f.Name+" is required"]++
				}
				continue
			}
			if _, err := f.Parse(raw); err != nil {
				bad[f.Name+" "+err.Error()]++
			}
			if f.Unique {
				if seen[f.Name] == nil {
					seen[f.Name] = map[string]bool{}
				}
				if seen[f.Name][string(raw)] {
					bad[f.Name+" must be unique"]++
				}
				seen[f.Name][string(raw)] = true
			}
		}
	})
	for problem, n := range bad {
		rv.Errors = append(rv.Errors, fmt.Sprintf("%d rows already there fail: %s", n, problem))
	}
	return rv, err
}

func (p *Platform) showTable(w http.ResponseWriter, r *http.Request) {
	t, ok := p.table(w, r)
	if !ok {
		return
	}
	n, err := p.Store.CountRecords(t.Project, t.Name)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	rv, err := p.review(t)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: map[string]any{"table": t, "records": n, "review": rv}})
}

func (p *Platform) createTable(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := p.Projects.Get(name); !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !p.decode(w, r, &in, 4096) {
		return
	}
	t := tables.Table{Project: name, Name: in.Name, Description: in.Description, Access: tables.Private,
		Draft: []tables.Field{}, Versions: []tables.Version{}}
	if err := p.Defs.PutTable(t, true); err != nil {
		p.tableFailed(w, r, err)
		return
	}
	writeJSON(w, 201, envelope{Data: t})
}

func (p *Platform) tableFailed(w http.ResponseWriter, r *http.Request, err error) {
	if e := err.Error(); len(e) > 9 && e[:9] == "invalid: " {
		p.fail(w, r, 422, "VALIDATION_FAILED", e[9:], false)
		return
	}
	p.failed(w, r, err)
}

// updateTable saves the draft, the description or who may reach it. Access
// applies at once, to every version; the draft only when published.
func (p *Platform) updateTable(w http.ResponseWriter, r *http.Request) {
	p.writes.Lock()
	defer p.writes.Unlock()
	t, ok := p.table(w, r)
	if !ok {
		return
	}
	var in struct {
		Description *string         `json:"description"`
		Access      *string         `json:"access"`
		NoKeys      *bool           `json:"no_keys"`
		Fields      *[]tables.Field `json:"fields"`
	}
	if !p.decode(w, r, &in, 64<<10) {
		return
	}
	if in.Description != nil {
		t.Description = *in.Description
	}
	if in.Access != nil {
		t.Access = *in.Access
	}
	set(&t.NoKeys, in.NoKeys)
	if in.Fields != nil {
		t.Draft = *in.Fields
	}
	if err := p.Defs.PutTable(t, false); err != nil {
		p.tableFailed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: t})
}

func (p *Platform) publishTable(w http.ResponseWriter, r *http.Request) {
	p.writes.Lock()
	defer p.writes.Unlock()
	t, ok := p.table(w, r)
	if !ok {
		return
	}
	rv, err := p.review(t)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	if len(rv.Errors) > 0 {
		p.fail(w, r, 409, "PUBLISH_BLOCKED", rv.Errors[0], false)
		return
	}
	v := tables.Version{Version: rv.Version, Fields: t.Draft, PublishedAt: time.Now().UTC().Format(time.RFC3339)}
	t.Versions = append(t.Versions[:len(t.Versions):len(t.Versions)], v)
	if err := p.Defs.PutTable(t, false); err != nil {
		p.tableFailed(w, r, err)
		return
	}
	p.index(t)
	writeJSON(w, 201, envelope{Data: v})
}

func (p *Platform) retireVersion(w http.ResponseWriter, r *http.Request) {
	p.writes.Lock()
	defer p.writes.Unlock()
	t, ok := p.table(w, r)
	if !ok {
		return
	}
	n, _ := strconv.Atoi(r.PathValue("version"))
	latest, _ := t.Latest()
	if _, found := t.Version(n); !found {
		p.failed(w, r, definitions.ErrNotFound)
		return
	}
	if n == latest.Version {
		p.fail(w, r, 409, "LATEST_VERSION", "The newest version cannot be retired. Publish a newer one first.", false)
		return
	}
	t.Versions = append([]tables.Version{}, t.Versions...)
	t.Versions[n-1].Retired = true
	if err := p.Defs.PutTable(t, false); err != nil {
		p.tableFailed(w, r, err)
		return
	}
	p.index(t)
	w.WriteHeader(204)
}

func (p *Platform) deleteTable(w http.ResponseWriter, r *http.Request) {
	p.writes.Lock()
	defer p.writes.Unlock()
	t, ok := p.table(w, r)
	if !ok {
		return
	}
	if r.URL.Query().Get("confirm") != t.Name {
		p.fail(w, r, 422, "CONFIRM_REQUIRED", "Add ?confirm= with the table's name to delete it.", false)
		return
	}
	err := p.Defs.DeleteTable(t.Project, t.Name)
	if err == nil {
		err = p.Store.SetIndexes(t.Project, t.Name, nil)
	}
	if err == nil {
		err = p.Store.DeleteTable(t.Project, t.Name)
	}
	if err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

// indexes are what a table's live versions look up or order by.
func indexes(t tables.Table) []store.Index {
	seen := map[store.Index]bool{}
	out := []store.Index{}
	add := func(x store.Index) {
		if !seen[x] {
			seen[x], out = true, append(out, x)
		}
	}
	for _, v := range t.Versions {
		if v.Retired {
			continue
		}
		for _, f := range v.Fields {
			if f.Unique || f.Filterable || (f.Sortable && f.Type != "decimal") {
				add(store.Index{Field: f.Name})
			}
			if f.Sortable && f.Type == "decimal" {
				add(store.Index{Field: f.Name, Numeric: true})
			}
		}
	}
	return out
}

// index makes a table's indexes match its declarations. A failure costs
// speed, not correctness, so it is logged rather than refused.
func (p *Platform) index(t tables.Table) {
	if err := p.Store.SetIndexes(t.Project, t.Name, indexes(t)); err != nil {
		p.Log.Error("index", "project", t.Project, "table", t.Name, "err", err)
	}
}

// projectAPI describes a project's published tables.
func (p *Platform) projectAPI(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	paths := map[string]any{}
	for _, t := range p.Defs.Tables(name) {
		for _, v := range t.Versions {
			if v.Retired {
				continue
			}
			props, required := map[string]any{}, []string{}
			for _, f := range v.Fields {
				kind := map[string]any{"type": "string"}
				switch f.Type {
				case "integer", "boolean":
					kind["type"] = f.Type
				case "date":
					kind["format"] = "date"
				case "datetime":
					kind["format"] = "date-time"
				case "email":
					kind["format"] = "email"
				case "choice":
					kind["enum"] = f.Choices
				case "json":
					kind = map[string]any{}
				}
				props[f.Name] = kind
				if f.Required && f.Default == nil {
					required = append(required, f.Name)
				}
			}
			content := func(required []string) map[string]any {
				schema := map[string]any{"type": "object", "properties": props}
				if len(required) > 0 {
					schema["required"] = required
				}
				return map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": schema}}}
			}
			// What each call answers when it works, and how it can be refused.
			op := func(summary, status, means string, refusals ...int) map[string]any {
				answers := map[string]any{status: map[string]any{"description": means}}
				for _, code := range append(refusals, 401, 403, 429) {
					answers[strconv.Itoa(code)] = map[string]any{"description": http.StatusText(code)}
				}
				return map[string]any{"summary": summary, "responses": answers}
			}
			create := op("Create", "201", "Created", 400, 409, 413, 422)
			create["requestBody"] = content(required)
			change := op("Change", "200", "Changed", 400, 404, 409, 412, 413, 422)
			change["requestBody"] = content(nil) // only the fields to change
			base := fmt.Sprintf("/api/v%d/%s/%s", v.Version, t.Project, t.Name)
			paths[base] = map[string]any{"get": op("List", "200", "OK", 400), "post": create}
			paths[base+"/{id}"] = map[string]any{"parameters": []any{map[string]any{"name": "id", "in": "path", "required": true,
				"schema": map[string]any{"type": "string"}}}, "get": op("Read", "200", "OK", 404), "patch": change,
				"delete": op("Delete", "204", "Deleted", 404, 412)}
		}
	}
	writeJSON(w, 200, map[string]any{
		"openapi": "3.1.0",
		"info":    map[string]string{"title": name, "version": Version},
		"paths":   paths,
		"components": map[string]any{"securitySchemes": map[string]any{
			"key":    map[string]string{"type": "apiKey", "in": "header", "name": "X-API-Key"},
			"signIn": map[string]string{"type": "http", "scheme": "bearer", "bearerFormat": "Firebase ID token"},
		}},
		"security": []any{map[string]any{"key": []string{}}, map[string]any{"signIn": []string{}}},
	})
}

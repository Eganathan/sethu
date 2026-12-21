package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/Eganathan/sethu/internal/store"
	"github.com/Eganathan/sethu/internal/tables"
)

// call is one request to a table, after access has been decided.
type tableCall struct {
	table   tables.Table
	version tables.Version
	reach   reach
}

// open finds the table and version and checks the caller, or answers.
func (p *Platform) openTable(w http.ResponseWriter, r *http.Request, write bool) (tableCall, bool) {
	var c tableCall
	n, project, name, ok := dataPath(r.URL.Path)
	if !ok {
		p.fail(w, r, 404, "NOT_FOUND", "Not found.", false)
		return c, false
	}
	table, found := p.Defs.Table(project, name)
	pr, signedIn := principalOf(r)
	c.table, c.reach = table, reachTable(pr, signedIn, table, write)
	// A caller with no business here learns nothing about which tables exist.
	if !found {
		if signedIn && (pr.Project == project || pr.Has("owner")) {
			p.fail(w, r, 404, "NOT_FOUND", "No such table.", false)
		} else {
			p.forbidden(w, r)
		}
		return c, false
	}
	if !c.reach.allowed {
		p.forbidden(w, r)
		return c, false
	}
	c.version, ok = table.Version(n)
	if !ok {
		p.fail(w, r, 404, "NOT_FOUND", "That version of the table is not published.", false)
		return c, false
	}
	if c.version.Retired {
		p.fail(w, r, 410, "VERSION_RETIRED", "That version has been retired.", false)
		return c, false
	}
	return c, true
}

// present shows a record as this version declares it.
func present(rec store.Record, v tables.Version) map[string]any {
	var data map[string]json.RawMessage
	_ = json.Unmarshal([]byte(rec.Data), &data)
	out := map[string]any{"id": rec.ID, "created_at": rec.CreatedAt, "updated_at": rec.UpdatedAt, "revision": rec.Revision}
	for _, f := range v.Fields {
		if raw, ok := data[f.Name]; ok {
			out[f.Name] = raw
		} else {
			out[f.Name] = nil
		}
	}
	return out
}

// uniqueValues are the values that must not repeat, by the rules of this
// version and of the newest one.
func uniqueValues(c tableCall, data map[string]any) map[string]any {
	latest, _ := c.table.Latest()
	out := map[string]any{}
	for _, f := range slices.Concat(c.version.Fields, latest.Fields) {
		if v, ok := data[f.Name]; ok && f.Unique {
			out[f.Name] = v
		}
	}
	return out
}

func (p *Platform) readInput(w http.ResponseWriter, r *http.Request) (map[string]json.RawMessage, []byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxPayloadBytes))
	if err != nil {
		p.fail(w, r, 413, "PAYLOAD_TOO_LARGE", "Largest request is 256 KB.", false)
		return nil, nil, false
	}
	var input map[string]json.RawMessage
	if err := json.Unmarshal(body, &input); err != nil || input == nil {
		p.fail(w, r, 400, "MALFORMED", "Send a JSON object of fields.", false)
		return nil, nil, false
	}
	return input, body, true
}

func (p *Platform) invalid(w http.ResponseWriter, r *http.Request, wrong map[string]string) {
	var b errorBody
	b.Error.Code, b.Error.Message = "VALIDATION_FAILED", "Some fields are not valid."
	b.Error.Details, b.Error.RequestID = wrong, requestID(r)
	writeJSON(w, 422, b)
}

func (p *Platform) writeFailed(w http.ResponseWriter, r *http.Request, err error) {
	var dup store.Duplicate
	switch {
	case errors.As(err, &dup):
		p.fail(w, r, 409, "DUPLICATE", dup.Field+" is already used by another record.", false)
	case errors.Is(err, store.ErrConflict):
		p.fail(w, r, 409, "IDEMPOTENCY_CONFLICT", "That Idempotency-Key was used with a different body.", false)
	case errors.Is(err, store.ErrStale):
		p.fail(w, r, 412, "REVISION_MISMATCH", "The record has changed since you read it.", true)
	default:
		p.failed(w, r, err)
	}
}

func (p *Platform) createRecord(w http.ResponseWriter, r *http.Request) {
	p.writes.RLock() // publishing waits for writes, and writes for publishing
	defer p.writes.RUnlock()
	c, ok := p.openTable(w, r, true)
	if !ok {
		return
	}
	input, body, ok := p.readInput(w, r)
	if !ok {
		return
	}
	data, wrong := tables.Apply(c.version.Fields, nil, input)
	tables.Complete(c.version.Fields, data, wrong)
	// A newer version's required fields are filled from their defaults.
	if latest, ok := c.table.Latest(); ok && latest.Version != c.version.Version {
		tables.Complete(latest.Fields, data, map[string]string{})
	}
	if len(wrong) > 0 {
		p.invalid(w, r, wrong)
		return
	}
	stored, _ := json.Marshal(data)
	sum := sha256.Sum256(body)
	rec, created, err := p.Store.InsertRecord(c.table.Project, c.table.Name, c.reach.maker, string(stored),
		r.Header.Get("Idempotency-Key"), hex.EncodeToString(sum[:]), uniqueValues(c, data), p.quota())
	if err != nil {
		p.writeFailed(w, r, err)
		return
	}
	status := 201
	if !created {
		status = 200
	}
	w.Header().Set("ETag", etag(rec))
	writeJSON(w, status, envelope{Data: present(rec, c.version)})
}

func etag(rec store.Record) string { return `"r` + strconv.Itoa(rec.Revision) + `"` }

func (p *Platform) getRecord(w http.ResponseWriter, r *http.Request) {
	c, ok := p.openTable(w, r, false)
	if !ok {
		return
	}
	rec, err := p.Store.GetRecord(c.table.Project, c.table.Name, r.PathValue("id"), c.reach.owner)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	w.Header().Set("ETag", etag(rec))
	writeJSON(w, 200, envelope{Data: present(rec, c.version)})
}

// updateRecord changes the fields sent; null clears one. If-Match, when sent,
// must name the current revision.
func (p *Platform) updateRecord(w http.ResponseWriter, r *http.Request) {
	p.writes.RLock()
	defer p.writes.RUnlock()
	c, ok := p.openTable(w, r, true)
	if !ok {
		return
	}
	rec, err := p.Store.GetRecord(c.table.Project, c.table.Name, r.PathValue("id"), c.reach.owner)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	if match := r.Header.Get("If-Match"); match != "" && match != etag(rec) {
		p.writeFailed(w, r, store.ErrStale)
		return
	}
	input, _, ok := p.readInput(w, r)
	if !ok {
		return
	}
	var kept map[string]json.RawMessage
	_ = json.Unmarshal([]byte(rec.Data), &kept)
	old := map[string]any{}
	for name, raw := range kept {
		old[name] = raw
		if f, known := c.version.Find(name); known {
			if v, err := f.Parse(raw); err == nil {
				old[name] = v
			}
		}
	}
	data, wrong := tables.Apply(c.version.Fields, old, input)
	for name := range input {
		if f, known := c.version.Find(name); known && f.Required {
			if _, present := data[name]; !present {
				wrong[name] = "is required"
			}
		}
	}
	if len(wrong) > 0 {
		p.invalid(w, r, wrong)
		return
	}
	stored, _ := json.Marshal(data)
	// Only what this request changes is checked again.
	changed := map[string]any{}
	for name := range input {
		if v, ok := data[name]; ok {
			changed[name] = v
		}
	}
	next, err := p.Store.UpdateRecord(c.table.Project, c.table.Name, rec.ID, string(stored), rec.Revision,
		uniqueValues(c, changed), p.quota())
	if err != nil {
		p.writeFailed(w, r, err)
		return
	}
	w.Header().Set("ETag", etag(next))
	writeJSON(w, 200, envelope{Data: present(next, c.version)})
}

func (p *Platform) deleteRecord(w http.ResponseWriter, r *http.Request) {
	c, ok := p.openTable(w, r, true)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if match := r.Header.Get("If-Match"); match != "" {
		rec, err := p.Store.GetRecord(c.table.Project, c.table.Name, id, c.reach.owner)
		if err != nil {
			p.failed(w, r, err)
			return
		}
		if match != etag(rec) {
			p.writeFailed(w, r, store.ErrStale)
			return
		}
	}
	if err := p.Store.DeleteRecord(c.table.Project, c.table.Name, id, c.reach.owner); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

// listRecords takes filter.<field>=value, search=text, sort=field or -field,
// page_size and cursor, and only for fields declared to allow it.
func (p *Platform) listRecords(w http.ResponseWriter, r *http.Request) {
	c, ok := p.openTable(w, r, false)
	if !ok {
		return
	}
	size, ok := p.pageSize(w, r)
	if !ok {
		return
	}
	q := store.RecordQuery{Project: c.table.Project, Table: c.table.Name, Owner: c.reach.owner,
		Equals: map[string]any{}, Limit: size + 1}
	refuse := func(msg string) { p.fail(w, r, 400, "UNKNOWN_PARAMETER", msg, false) }
	for name, values := range r.URL.Query() {
		value := values[0]
		switch {
		case name == "page_size" || name == "cursor":
		case name == "search":
			q.Search = value
		case name == "sort":
			field, desc := strings.CutPrefix(value, "-")
			f, known := c.version.Find(field)
			if !known || !f.Sortable {
				refuse("Cannot sort by " + field + ".")
				return
			}
			q.Sort, q.Desc, q.Numeric = field, desc, f.Type == "decimal"
		case strings.HasPrefix(name, "filter."):
			field := strings.TrimPrefix(name, "filter.")
			f, known := c.version.Find(field)
			if !known || !f.Filterable {
				refuse("Cannot filter by " + field + ".")
				return
			}
			raw := value // numbers and true/false are written bare
			if f.Type != "integer" && f.Type != "boolean" {
				b, _ := json.Marshal(value)
				raw = string(b)
			}
			v, err := f.Parse(json.RawMessage(raw))
			if err != nil || v == nil {
				p.invalid(w, r, map[string]string{field: "is not a value of this field"})
				return
			}
			q.Equals[field] = v
		default:
			refuse("Unknown parameter: " + name)
			return
		}
	}
	for _, f := range c.version.Fields {
		if f.Searchable {
			q.SearchIn = append(q.SearchIn, f.Name)
		}
	}
	// The cursor belongs to one query and caller, and pins which rows exist.
	asked := r.URL.Query()
	asked.Del("cursor")
	owner := ""
	if c.reach.owner != nil {
		owner = *c.reach.owner
	}
	sum := sha256.Sum256([]byte(r.URL.Path + "?" + asked.Encode() + "|" + owner))
	mark := hex.EncodeToString(sum[:8])
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		raw, err := hex.DecodeString(cursor)
		parts := strings.Split(string(raw), ":")
		if err != nil || len(parts) != 3 || parts[2] != mark {
			p.fail(w, r, 400, "BAD_CURSOR", "The cursor is malformed or belongs to another query.", false)
			return
		}
		q.Snapshot, _ = strconv.ParseInt(parts[0], 10, 64)
		q.Offset, _ = strconv.Atoi(parts[1])
		q.Offset = max(q.Offset, 0)
	}
	records, snapshot, err := p.Store.ListRecords(q)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	page := &pageInfo{PageSize: size}
	if len(records) > size {
		records = records[:size]
		page.HasMore = true
		page.NextCursor = hex.EncodeToString([]byte(fmt.Sprintf("%d:%d:%s", snapshot, q.Offset+size, mark)))
	}
	out := []map[string]any{}
	for _, rec := range records {
		out = append(out, present(rec, c.version))
	}
	writeJSON(w, 200, envelope{Data: out, Page: page})
}

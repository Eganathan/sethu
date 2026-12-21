package platform

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"time"

	"github.com/Eganathan/sethu/internal/store"
)

const maxTTL = 10 * 365 * 24 * 60 * 60 // seconds

var (
	collectionPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	keyPattern        = regexp.MustCompile(`^[A-Za-z0-9._:@-]{1,200}$`)
)

type itemView struct {
	Key       string          `json:"key"`
	Value     json.RawMessage `json:"value"`
	ExpiresAt string          `json:"expires_at,omitempty"`
	UpdatedAt string          `json:"updated_at"`
	Revision  int             `json:"revision"`
}

func viewItem(it store.Item) itemView {
	v := itemView{Key: it.Key, Value: json.RawMessage(it.Value), UpdatedAt: it.UpdatedAt, Revision: it.Revision}
	if it.ExpiresAt > 0 {
		v.ExpiresAt = time.Unix(it.ExpiresAt, 0).UTC().Format(time.RFC3339)
	}
	return v
}

// names checks the collection and key in the path.
func (p *Platform) names(w http.ResponseWriter, r *http.Request, withKey bool) (collection, key string, ok bool) {
	collection, key = r.PathValue("collection"), r.PathValue("key")
	if !collectionPattern.MatchString(collection) {
		p.fail(w, r, 422, "VALIDATION_FAILED", "A collection is small letters, digits, _ and -, at most 40.", false)
		return "", "", false
	}
	if withKey && (!keyPattern.MatchString(key) || key == "." || key == "..") {
		p.fail(w, r, 422, "VALIDATION_FAILED", "A key is letters, digits and . _ : @ -, at most 200.", false)
		return "", "", false
	}
	return collection, key, true
}

func (p *Platform) listCollections(w http.ResponseWriter, r *http.Request) {
	list, err := p.Store.Collections(r.PathValue("name"))
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: list, Page: &pageInfo{PageSize: len(list)}})
}

func (p *Platform) listItems(w http.ResponseWriter, r *http.Request) {
	collection, _, ok := p.names(w, r, false)
	if !ok || !p.known(w, r, "prefix", "page_size", "cursor") {
		return
	}
	size, ok := p.pageSize(w, r)
	if !ok {
		return
	}
	after, err := hex.DecodeString(r.URL.Query().Get("cursor"))
	if err != nil {
		p.fail(w, r, 400, "BAD_CURSOR", "The cursor is malformed.", false)
		return
	}
	items, err := p.Store.ListItems(r.PathValue("name"), collection, r.URL.Query().Get("prefix"), string(after), size+1)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	page := &pageInfo{PageSize: size}
	if len(items) > size {
		items = items[:size]
		page.HasMore, page.NextCursor = true, hex.EncodeToString([]byte(items[size-1].Key))
	}
	out := []itemView{}
	for _, it := range items {
		out = append(out, viewItem(it))
	}
	writeJSON(w, 200, envelope{Data: out, Page: page})
}

func (p *Platform) getItem(w http.ResponseWriter, r *http.Request) {
	collection, key, ok := p.names(w, r, true)
	if !ok {
		return
	}
	it, err := p.Store.GetItem(r.PathValue("name"), collection, key)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: viewItem(it)})
}

// putItem writes {"value": any JSON, "ttl": seconds}; no ttl keeps it.
func (p *Platform) putItem(w http.ResponseWriter, r *http.Request) {
	collection, key, ok := p.names(w, r, true)
	if !ok {
		return
	}
	var in struct {
		Value json.RawMessage `json:"value"`
		TTL   int64           `json:"ttl"`
	}
	if !p.decode(w, r, &in, MaxPayloadBytes+1024) {
		return
	}
	var value bytes.Buffer
	if len(in.Value) == 0 || json.Compact(&value, in.Value) != nil {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Send a value.", false)
		return
	}
	if value.Len() > MaxPayloadBytes {
		p.fail(w, r, 413, "PAYLOAD_TOO_LARGE", "A value is at most 256 KB.", false)
		return
	}
	if in.TTL < 0 || in.TTL > maxTTL {
		p.fail(w, r, 422, "VALIDATION_FAILED", "ttl is a number of seconds, at most ten years.", false)
		return
	}
	var expires int64
	if in.TTL > 0 {
		expires = time.Now().Unix() + in.TTL
	}
	it, err := p.Store.PutItem(r.PathValue("name"), collection, key, value.String(), expires, p.quota())
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: viewItem(it)})
}

func (p *Platform) deleteItem(w http.ResponseWriter, r *http.Request) {
	collection, key, ok := p.names(w, r, true)
	if !ok {
		return
	}
	if err := p.Store.DeleteItem(r.PathValue("name"), collection, key); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

func (p *Platform) deleteCollection(w http.ResponseWriter, r *http.Request) {
	collection, _, ok := p.names(w, r, false)
	if !ok {
		return
	}
	if err := p.Store.DeleteCollection(r.PathValue("name"), collection); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

package platform

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/projects"
	"github.com/Eganathan/sethu/internal/store"
)

// KeyScopes is what a project key may be given.
var KeyScopes = []string{"data.read", "data.write", "store.read", "store.write", "events.read", "events.write", "jobs.read", "jobs.run", "ops.read", "ai.use", "announce.send"}

type keyView struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	CreatedAt string   `json:"created_at"`
	RevokedAt string   `json:"revoked_at,omitempty"`
	Addresses string   `json:"addresses,omitempty"`
}

// SethuScopes is what a key tied to no project may be given. Project data
// stays with project keys.
var SethuScopes = []string{"ai.use", "announce.send", "smriti.read", "smriti.write", "smriti.feedback"}

// sethuKey tells a Sethu key from the owner's own rows, which share the table.
func sethuKey(k store.APIKey) bool {
	return k.Project == "" && !strings.HasPrefix(k.Name, auth.OwnerName)
}

func views(keys []store.APIKey) []keyView {
	out := []keyView{}
	for _, k := range keys {
		if k.RevokedAt != "" {
			continue // replaced or ended: nothing to show
		}
		out = append(out, keyView{k.ID, k.Name, strings.Split(k.Scopes, ","), k.CreatedAt, k.RevokedAt, k.Addresses})
	}
	return out
}

func (p *Platform) listKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := p.Store.ListKeys(r.PathValue("name"))
	if err != nil {
		p.failed(w, r, err)
		return
	}
	writeJSON(w, 200, envelope{Data: views(keys), Page: &pageInfo{PageSize: len(views(keys))}})
}

func (p *Platform) listSethuKeys(w http.ResponseWriter, r *http.Request) {
	rows, err := p.Store.ListKeys("")
	if err != nil {
		p.failed(w, r, err)
		return
	}
	keys := slices.DeleteFunc(rows, func(k store.APIKey) bool { return !sethuKey(k) })
	writeJSON(w, 200, envelope{Data: views(keys), Page: &pageInfo{PageSize: len(views(keys))}})
}

func (p *Platform) revokeSethuKey(w http.ResponseWriter, r *http.Request) {
	rows, err := p.Store.ListKeys("")
	if err != nil {
		p.failed(w, r, err)
		return
	}
	id := r.PathValue("id")
	if !slices.ContainsFunc(rows, func(k store.APIKey) bool { return k.ID == id && sethuKey(k) }) {
		p.fail(w, r, 404, "NOT_FOUND", "No such key.", false)
		return
	}
	if err := p.Store.DeleteKey(id, ""); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

func (p *Platform) createSethuKey(w http.ResponseWriter, r *http.Request) {
	p.mintKey(w, r, "", SethuScopes)
}

func (p *Platform) createKey(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := p.Projects.Get(name); !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	p.mintKey(w, r, name, KeyScopes)
}

// mintKey makes a key for a project, or for Sethu itself when name is "".
func (p *Platform) mintKey(w http.ResponseWriter, r *http.Request, name string, allowed []string) {
	var in struct {
		Name      string   `json:"name"`
		Scopes    []string `json:"scopes"`
		Addresses []string `json:"addresses"`
	}
	if !p.decode(w, r, &in, 4096) {
		return
	}
	if !projects.ValidName(in.Name) || strings.HasPrefix(in.Name, auth.OwnerName) {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Name the key with small letters, digits and -.", false)
		return
	}
	if len(in.Scopes) == 0 || slices.ContainsFunc(in.Scopes, func(s string) bool { return !slices.Contains(allowed, s) }) {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Choose at least one of: "+strings.Join(allowed, ", "), false)
		return
	}
	addresses := []string{}
	for _, a := range in.Addresses {
		if a = strings.TrimSpace(a); a == "" {
			continue
		}
		_, one := netip.ParseAddr(a)
		if _, ranged := netip.ParsePrefix(a); one != nil && ranged != nil {
			p.fail(w, r, 422, "VALIDATION_FAILED", a+" is not an IP address or range.", false)
			return
		}
		addresses = append(addresses, a)
	}
	if n, err := p.Store.LiveKeys(in.Name, name); err != nil || n > 0 {
		p.fail(w, r, 409, "NAME_TAKEN", "A live key already has that name.", false)
		return
	}
	plain, hash := auth.NewAPIKey()
	if err := p.Store.CreateKey(store.APIKey{Name: in.Name, Project: name,
		Scopes: strings.Join(in.Scopes, ","), KeyHash: hash, Addresses: strings.Join(addresses, ",")}); err != nil {
		p.failed(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 201, envelope{Data: map[string]string{"key": plain}})
}

func (p *Platform) revokeKey(w http.ResponseWriter, r *http.Request) {
	if err := p.Store.DeleteKey(r.PathValue("id"), r.PathValue("name")); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

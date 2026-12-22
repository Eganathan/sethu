package platform

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/tables"
)

var dataAddress = regexp.MustCompile(`^/api/(v[1-9][0-9]{0,5})/([a-z][a-z0-9-]{1,39})/([a-z][a-z0-9_-]{0,39})(/[A-Za-z0-9]{1,64})?$`)

// dataPath reads a table address: /api/v{version}/{project}/{table}[/{id}].
// The platform's own addresses are not table addresses.
func dataPath(path string) (version int, project, table string, ok bool) {
	m := dataAddress.FindStringSubmatch(path)
	if m == nil {
		return 0, "", "", false
	}
	switch m[2] { // reserved project names
	case "projects", "events", "jobs", "metrics", "me", "cron", "system", "settings", "backup", "owner", "telegram", "scripts":
		return 0, "", "", false
	}
	version, _ = strconv.Atoi(m[1][1:])
	return version, m[2], m[3], true
}

// publicRead reports a request anyone may make without signing in.
func (p *Platform) publicRead(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	_, project, table, ok := dataPath(r.URL.Path)
	if !ok {
		return false
	}
	t, found := p.Defs.Table(project, table)
	return found && t.Access == tables.Public
}

// resolve identifies the caller. Sign-in tokens are checked against the
// Firebase project set on this server.
func (p *Platform) resolve(r *http.Request) (auth.Principal, error) {
	resolver := p.Resolver
	if id := p.Defs.Settings().FirebaseProject; id != "" {
		p.verifierMu.Lock()
		if p.verifierID != id {
			p.verifierID, p.verifier = id, p.NewVerifier(id)
		}
		resolver.Verifier = p.verifier
		p.verifierMu.Unlock()
	}
	pr, err := resolver.Resolve(r)
	if err != nil {
		return pr, err
	}
	return p.secondStep(r, pr)
}

// reach is what a caller may do with a table.
type reach struct {
	allowed bool
	owner   *string // not nil: only this person's rows
	maker   string  // who a new row belongs to
}

// reachTable decides: the owner and the project's keys always; otherwise the
// table's own choice. Who a row belongs to comes from the token, never from
// what was sent.
func reachTable(pr auth.Principal, signedIn bool, t tables.Table, write bool) reach {
	scope := "data.read"
	if write {
		scope = "data.write"
	}
	if signedIn {
		switch {
		case pr.Project == "" && (pr.Has(auth.OwnerScope) || pr.Has(scope)):
			return reach{allowed: true}
		case pr.Kind == "api_key":
			return reach{allowed: !t.NoKeys && pr.Project == t.Project && pr.Has(scope)}
		case pr.Kind == "human" && t.Access == tables.Personal:
			me := pr.Name
			return reach{allowed: true, owner: &me, maker: me}
		case pr.Kind == "human" && t.Access == tables.Shared:
			return reach{allowed: !write}
		}
	}
	return reach{allowed: t.Access == tables.Public && !write}
}

// --- browsers ---

// siteAllowed matches a browser's origin against the allowed websites.
// "example.com" means https; "*.example.com" means any of its subdomains.
func siteAllowed(origin string, sites []string) bool {
	u, err := url.Parse(strings.ToLower(origin))
	if err != nil || u.Host == "" {
		return false
	}
	for _, site := range sites {
		scheme, host, found := strings.Cut(site, "://")
		if !found {
			scheme, host = "https", site
		}
		if u.Scheme != scheme {
			continue
		}
		if parent, wild := strings.CutPrefix(host, "*."); wild {
			if strings.HasSuffix(u.Host, "."+parent) {
				return true
			}
		} else if u.Host == host {
			return true
		}
	}
	return false
}

// cors lets the listed websites' pages call tables. Without these headers a
// browser refuses the call; scripts are not affected, keys and sign-in are
// what protect the data.
func (p *Platform) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if _, _, _, data := dataPath(r.URL.Path); data && origin != "" {
			w.Header().Add("Vary", "Origin")
			if siteAllowed(origin, p.Defs.Settings().AllowedSites) {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Access-Control-Expose-Headers", "ETag, X-Request-Id, Retry-After")
				if r.Method == http.MethodOptions {
					h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE")
					h.Set("Access-Control-Allow-Headers", "Authorization, X-API-Key, Content-Type, Idempotency-Key, If-Match")
					h.Set("Access-Control-Max-Age", "600")
					w.WriteHeader(204)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

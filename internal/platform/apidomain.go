package platform

import (
	"context"
	"net"
	"net/http"
	"regexp"
	"strings"

	"github.com/Eganathan/sethu/internal/projects"
)

// On the API domain every project has short addresses of its own, and nothing
// else is served: no UI and no management. Elsewhere the long addresses work
// as before.
//
//	/{project}/v1/{table}[/{id}]
//	/{project}/store[/{collection}[/{key}]]
//	/{project}/hooks/{name}[/{secret}]
//	/{project}/jobs/{name}/run
//	/{project}/docs
var (
	shortData  = regexp.MustCompile(`^/([a-z][a-z0-9-]{1,39})/(v[1-9][0-9]{0,5})(/[a-z][a-z0-9_-]{0,39}(?:/[A-Za-z0-9]{1,64})?)$`)
	shortStore = regexp.MustCompile(`^/([a-z][a-z0-9-]{1,39})/store(/[^/]+(?:/[^/]+)?)?$`)
	shortHook  = regexp.MustCompile(`^/([a-z][a-z0-9-]{1,39})/hooks/([a-z][a-z0-9-]{1,39})(/[A-Za-z0-9]+)?$`)
	shortJob   = regexp.MustCompile(`^/([a-z][a-z0-9-]{1,39})/jobs/([a-z][a-z0-9-]{1,39})/run$`)
	shortDocs  = regexp.MustCompile(`^/([a-z][a-z0-9-]{1,39})/docs$`)
)

// host is the name the caller used, without a port.
func (p *Platform) host(r *http.Request) string {
	host := r.Host
	if p.Defs.Settings().TrustProxy {
		if forwarded := r.Header.Get("X-Forwarded-Host"); forwarded != "" {
			host, _, _ = strings.Cut(forwarded, ",")
		}
	}
	if name, _, err := net.SplitHostPort(strings.TrimSpace(host)); err == nil {
		host = name
	}
	return strings.ToLower(strings.TrimSpace(host))
}

// longPath is the usual address for a short one, or "" for anything the API
// domain does not serve.
func (p *Platform) longPath(path string) string {
	if path == "/healthz" {
		return path
	}
	// Sethu's own words are never a project: /api/… is not one here.
	if first, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/"); projects.IsReserved(first) {
		return ""
	}
	if m := shortData.FindStringSubmatch(path); m != nil {
		return "/api/" + m[2] + "/" + m[1] + m[3]
	}
	if m := shortStore.FindStringSubmatch(path); m != nil {
		return "/api/v1/projects/" + m[1] + "/store" + m[2]
	}
	if m := shortHook.FindStringSubmatch(path); m != nil {
		if e, ok := p.Defs.Webhook(m[2]); ok && e.Project == m[1] {
			return "/hooks/" + m[2] + m[3]
		}
	}
	if m := shortJob.FindStringSubmatch(path); m != nil {
		if j, ok := p.Defs.Job(m[2]); ok && j.Project == m[1] {
			return "/api/v1/jobs/" + m[2] + "/run"
		}
	}
	if m := shortDocs.FindStringSubmatch(path); m != nil {
		return "/api/v1/projects/" + m[1] + "/docs"
	}
	return ""
}

func (p *Platform) apiDomain(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		domain := p.Defs.Settings().APIDomain
		if domain == "" || p.host(r) != domain {
			next.ServeHTTP(w, r)
			return
		}
		path := p.longPath(r.URL.Path)
		if path == "" {
			p.fail(w, r, 404, "NOT_FOUND", "Not found.", false)
			return
		}
		// The owner key has no place on the public domain: the front door
		// refuses it there, so it is never needed in an app.
		rewritten := r.Clone(context.WithValue(r.Context(), publicDomainKey{}, true))
		rewritten.URL.Path, rewritten.URL.RawPath = path, ""
		next.ServeHTTP(w, rewritten)
	})
}

type publicDomainKey struct{}

func onPublicDomain(r *http.Request) bool {
	v, _ := r.Context().Value(publicDomainKey{}).(bool)
	return v
}

// addresses are where a project's things are called, as the docs show them.
type addresses struct {
	base  string
	short bool
}

func (a addresses) table(project, table string, version int) string {
	if a.short {
		return a.base + "/" + project + "/v" + itoa(version) + "/" + table
	}
	return a.base + "/api/v" + itoa(version) + "/" + project + "/" + table
}

func (a addresses) store(project string) string {
	if a.short {
		return a.base + "/" + project + "/store"
	}
	return a.base + "/api/v1/projects/" + project + "/store"
}

func (a addresses) hook(project, name string) string {
	if a.short {
		return a.base + "/" + project + "/hooks/" + name
	}
	return a.base + "/hooks/" + name
}

func (a addresses) job(project, id string) string {
	if a.short {
		return a.base + "/" + project + "/jobs/" + id + "/run"
	}
	return a.base + "/api/v1/jobs/" + id + "/run"
}

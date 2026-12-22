package platform

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Eganathan/sethu/internal/auth"
)

// Wrong keys allowed in a minute before further wrong ones are turned away.
const failuresPerMinute = 30

type principalKey struct{}

func principalOf(r *http.Request) (auth.Principal, bool) {
	pr, ok := r.Context().Value(principalKey{}).(auth.Principal)
	return pr, ok
}

// open lists what needs no key: the health check, the UI's own files (they
// hold no data) and webhooks, which prove themselves their own way.
func open(path string) bool {
	return path == "/" || path == "/healthz" || path == "/ui" || path == commandsPath || path == signInPath ||
		strings.HasPrefix(path, "/ui/") || strings.HasPrefix(path, "/hooks/")
}

// frontDoor checks the key before anything else runs.
func (p *Platform) frontDoor(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if open(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		principal, err := p.resolve(r)
		if errors.Is(err, auth.ErrNoCredential) && p.publicRead(r) {
			// Anyone may read a public table, within one limit per table.
			_, project, table, _ := dataPath(r.URL.Path)
			if !p.allow("public:" + project + "/" + table) {
				p.tooMany(w, r, "Too many requests to this table. Try again in a minute.")
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			// The right key is looked up first, so this never locks the owner out.
			if !errors.Is(err, auth.ErrNoCredential) && !p.failures.take(failuresPerMinute) {
				p.tooMany(w, r, "Too many wrong keys. Try again in a minute.")
				return
			}
			p.unauthorized(w, r)
			return
		}
		// Nothing that can manage the server is accepted on the API domain. The
		// answer is the same as for a wrong key.
		if onPublicDomain(r) && principal.Project == "" && principal.Has(auth.OwnerScope) {
			p.unauthorized(w, r)
			return
		}
		if len(principal.Addresses) > 0 {
			// The same answer as a wrong key: a stolen one learns nothing.
			if a, ok := p.clientIP(r); !ok || !inList(a, principal.Addresses) {
				p.Log.Warn("key used from an address it is not allowed", "key", principal.Name, "address", a)
				p.unauthorized(w, r)
				return
			}
		}
		if !p.allow(principal.Kind + ":" + principal.Name) {
			p.tooMany(w, r, "Too many requests with this credential. Try again in a minute.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, principal)))
	})
}

// One answer for a missing, wrong or revoked key.
func (p *Platform) unauthorized(w http.ResponseWriter, r *http.Request) {
	p.fail(w, r, 401, "UNAUTHENTICATED", "A valid key is required.", false)
}

func (p *Platform) tooMany(w http.ResponseWriter, r *http.Request, msg string) {
	w.Header().Set("Retry-After", "60")
	p.fail(w, r, 429, "RATE_LIMITED", msg, true)
}

// take counts one use in a one-minute window and reports whether it fits.
func (rw *rateWindow) take(limit int) bool {
	rw.mu.Lock()
	defer rw.mu.Unlock()
	if time.Since(rw.start) > time.Minute {
		rw.start, rw.count = time.Now(), 0
	}
	rw.count++
	return rw.count <= limit
}

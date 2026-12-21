package platform

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// clientIP is the caller's address. Behind a proxy the connection comes from
// the proxy, so when told to trust it the address is the last one the proxy
// added to X-Forwarded-For; anything before that the caller could have typed.
func (p *Platform) clientIP(r *http.Request) (netip.Addr, bool) {
	return p.addressUnder(r, p.Defs.Settings().TrustProxy)
}

func (p *Platform) addressUnder(r *http.Request, trustProxy bool) (netip.Addr, bool) {
	if trustProxy {
		if list := r.Header.Values("X-Forwarded-For"); len(list) > 0 {
			parts := strings.Split(list[len(list)-1], ",")
			if a, err := netip.ParseAddr(strings.TrimSpace(parts[len(parts)-1])); err == nil {
				return a.Unmap(), true
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}

// inList reports whether an address is in a list of addresses and ranges.
func inList(a netip.Addr, list []string) bool {
	for _, entry := range list {
		if prefix, err := netip.ParsePrefix(entry); err == nil {
			if prefix.Contains(a) {
				return true
			}
		} else if one, err := netip.ParseAddr(entry); err == nil && one.Unmap() == a {
			return true
		}
	}
	return false
}

// blocked turns listed addresses away before anything else runs. The server
// itself is never blocked, so the console cannot be locked out.
func (p *Platform) blocked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if list := p.Defs.Settings().Blocked; len(list) > 0 {
			if a, ok := p.clientIP(r); ok && !a.IsLoopback() && inList(a, list) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

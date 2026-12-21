package platform

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
)

// Events a project sends on to its apps are signed with the project's signing
// secret, once it has one, so the app can tell they came from here.
const signatureHeader = "X-Sethu-Signature"

func signingName(project string) string { return "sign:" + project }

// sign is the header value for a body: "sha256=" and its HMAC.
func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// newSigningSecret makes or replaces the secret and shows it, this once.
func (p *Platform) newSigningSecret(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := p.Projects.Get(name); !ok {
		p.fail(w, r, 404, "NOT_FOUND", "No such project.", false)
		return
	}
	secret := newSecret()
	if err := p.Defs.SetNamedSecret(signingName(name), secret); err != nil {
		p.failed(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 201, envelope{Data: map[string]string{"secret": secret}})
}

func (p *Platform) removeSigningSecret(w http.ResponseWriter, r *http.Request) {
	if err := p.Defs.SetNamedSecret(signingName(r.PathValue("name")), ""); err != nil {
		p.failed(w, r, err)
		return
	}
	w.WriteHeader(204)
}

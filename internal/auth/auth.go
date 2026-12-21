// Package auth resolves callers to a principal with scopes.
//
// Machines use named, scoped API keys shown once and stored only as hashes
// . Humans use an external provider: Firebase Auth issues
// ID tokens, this platform verifies them by JWT public-key verification —
// no Admin SDK, no secret on the box. Verifiers are pluggable so the
// provider can change by config, not code. Provider-claimed roles are
// ignored; scopes come from local config.
package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

type Principal struct {
	Kind    string   `json:"kind"` // api_key | human
	Name    string   `json:"name"`
	Project string   `json:"project,omitempty"`
	Scopes  []string `json:"scopes"`
	// Addresses, if any, are the only ones an API key works from.
	Addresses []string `json:"addresses,omitempty"`
}

func (p Principal) Has(scope string) bool {
	for _, s := range p.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// NewAPIKey returns a key to show once; only its hash is stored.
func NewAPIKey() (plain, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	plain = "sethu_" + hex.EncodeToString(b)
	return plain, HashKey(plain)
}

func HashKey(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// Verifier verifies a bearer token and returns the subject.
type Verifier interface {
	Verify(token string) (subject string, err error)
}

type Resolver struct {
	Store      *store.Store
	Verifier   Verifier // nil disables human auth
	Identities []config.Identity
}

var ErrNoCredential = errors.New("no credential")
var ErrBadCredential = errors.New("bad credential")

// Resolve reads credentials from headers only, never query strings.
func (r Resolver) Resolve(req *http.Request) (Principal, error) {
	if k := req.Header.Get("X-API-Key"); k != "" {
		key, err := r.Store.KeyByHash(HashKey(k))
		if err != nil || key.RevokedAt != "" {
			return Principal{}, ErrBadCredential
		}
		pr := Principal{Kind: "api_key", Name: key.Name, Project: key.Project, Scopes: strings.Split(key.Scopes, ",")}
		if key.Addresses != "" {
			pr.Addresses = strings.Split(key.Addresses, ",")
		}
		return pr, nil
	}
	authz := req.Header.Get("Authorization")
	if strings.HasPrefix(authz, "Bearer ") && r.Verifier != nil {
		sub, err := r.Verifier.Verify(strings.TrimPrefix(authz, "Bearer "))
		if err != nil {
			return Principal{}, ErrBadCredential
		}
		for _, id := range r.Identities {
			if subtle.ConstantTimeCompare([]byte(id.Subject), []byte(sub)) == 1 {
				return Principal{Kind: "human", Name: sub, Scopes: id.Scopes}, nil
			}
		}
		// Verified identity with no local grant: authenticated, no scopes.
		return Principal{Kind: "human", Name: sub}, nil
	}
	return Principal{}, ErrNoCredential
}

// FirebaseVerifier verifies Firebase Auth ID tokens (RS256) against
// Google's published JWKS. Audience must be the Firebase project ID.
type FirebaseVerifier struct {
	ProjectID string
	Client    *http.Client

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	exp     time.Time
	fetched time.Time
}

const firebaseJWKS = "https://www.googleapis.com/service_accounts/v1/jwk/securetoken@system.gserviceaccount.com"

func (v *FirebaseVerifier) Verify(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", errors.New("malformed token")
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodeJSON(parts[0], &header); err != nil || header.Alg != "RS256" {
		return "", errors.New("unsupported token header")
	}
	var claims struct {
		Sub string `json:"sub"`
		Aud string `json:"aud"`
		Iss string `json:"iss"`
		Exp int64  `json:"exp"`
	}
	if err := decodeJSON(parts[1], &claims); err != nil {
		return "", err
	}
	if claims.Aud != v.ProjectID ||
		claims.Iss != "https://securetoken.google.com/"+v.ProjectID ||
		claims.Sub == "" || time.Now().Unix() > claims.Exp {
		return "", errors.New("token claims rejected")
	}
	key, err := v.key(header.Kid)
	if err != nil {
		return "", err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig); err != nil {
		return "", errors.New("bad signature")
	}
	return claims.Sub, nil
}

func decodeJSON(seg string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (v *FirebaseVerifier) key(kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.keys != nil && time.Now().Before(v.exp) {
		if k, ok := v.keys[kid]; ok {
			return k, nil
		}
	}
	// A made-up key id must not make Sethu call Google on every request.
	if time.Since(v.fetched) < time.Minute {
		return nil, fmt.Errorf("unknown signing key")
	}
	v.fetched = time.Now()
	client := v.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	resp, err := client.Get(firebaseJWKS)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var doc struct {
		Keys []struct {
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}
	v.keys = map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		nb, err1 := base64.RawURLEncoding.DecodeString(k.N)
		eb, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil {
			continue
		}
		e := 0
		for _, b := range eb {
			e = e<<8 | int(b)
		}
		v.keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}
	}
	v.exp = time.Now().Add(time.Hour)
	k, ok := v.keys[kid]
	if !ok {
		return nil, fmt.Errorf("unknown signing key")
	}
	return k, nil
}

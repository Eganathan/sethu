package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"
)

type google struct {
	key   *rsa.PrivateKey
	calls int
}

func (g *google) RoundTrip(*http.Request) (*http.Response, error) {
	g.calls++
	b64 := base64.RawURLEncoding.EncodeToString
	body, _ := json.Marshal(map[string]any{"keys": []any{map[string]string{
		"kid": "k1", "n": b64(g.key.N.Bytes()), "e": b64(big.NewInt(int64(g.key.E)).Bytes())}}})
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body))), Header: http.Header{}}, nil
}

func TestFirebaseTokens(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	g := &google{key: key}
	v := &FirebaseVerifier{ProjectID: "my-sites", Client: &http.Client{Transport: g}}
	token := func(signer *rsa.PrivateKey, header, claims map[string]any) string {
		part := func(m map[string]any) string {
			b, _ := json.Marshal(m)
			return base64.RawURLEncoding.EncodeToString(b)
		}
		text := part(header) + "." + part(claims)
		sum := sha256.Sum256([]byte(text))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, signer, crypto.SHA256, sum[:])
		return text + "." + base64.RawURLEncoding.EncodeToString(sig)
	}
	header := map[string]any{"alg": "RS256", "kid": "k1"}
	claims := func(change map[string]any) map[string]any {
		c := map[string]any{"sub": "alice", "aud": "my-sites", "iss": "https://securetoken.google.com/my-sites",
			"exp": time.Now().Add(time.Hour).Unix()}
		for k, val := range change {
			c[k] = val
		}
		return c
	}
	if sub, err := v.Verify(token(key, header, claims(nil))); err != nil || sub != "alice" {
		t.Fatalf("good token: %q %v", sub, err)
	}
	for name, bad := range map[string]string{
		"another project": token(key, header, claims(map[string]any{"aud": "theirs", "iss": "https://securetoken.google.com/theirs"})),
		"wrong issuer":    token(key, header, claims(map[string]any{"iss": "https://example.com"})),
		"expired":         token(key, header, claims(map[string]any{"exp": time.Now().Add(-time.Minute).Unix()})),
		"no subject":      token(key, header, claims(map[string]any{"sub": ""})),
		"wrong signer":    token(other, header, claims(nil)),
		"unsigned":        token(key, map[string]any{"alg": "none", "kid": "k1"}, claims(nil)),
		"not a token":     "abc",
	} {
		if _, err := v.Verify(bad); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	for range 5 {
		_, _ = v.Verify(token(key, map[string]any{"alg": "RS256", "kid": "made-up"}, claims(nil)))
	}
	if g.calls != 1 {
		t.Fatalf("made-up key ids caused %d fetches", g.calls)
	}
}

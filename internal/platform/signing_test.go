package platform

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

func TestSignedCallbacks(t *testing.T) {
	p, _, as := owner(t)
	var header, body string
	app := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		header, body = r.Header.Get(signatureHeader), string(b)
	}))
	t.Cleanup(app.Close)
	define(t, p, config.Endpoint{Name: "fwd", Project: "tools", Handler: "http_callback", CallbackURL: app.URL, AllowUnsigned: true})
	send := func() {
		ev, _, err := p.Store.AppendEvent(store.Event{Project: "tools", Type: "webhook", Source: "fwd", Payload: `{"a":1}`})
		if err != nil {
			t.Fatal(err)
		}
		p.handle(context.Background(), ev)
	}
	send()
	if header != "" || body == "" {
		t.Fatalf("unsigned until asked: %q", header)
	}
	secret := as(201, "POST", "/api/v1/projects/tools/signing-secret", "")["secret"].(string)
	send()
	if header != sign(secret, []byte(body)) || !strings.HasPrefix(header, "sha256=") {
		t.Fatalf("signature: %q", header)
	}
	if got := as(200, "GET", "/api/v1/projects/tools", ""); got["signing"] != true || strings.Contains(toJSON(got), secret) {
		t.Fatalf("the secret is shown once only: %v", got)
	}
	as(404, "POST", "/api/v1/projects/nope/signing-secret", "")
	as(204, "DELETE", "/api/v1/projects/tools/signing-secret", "")
	send()
	if header != "" {
		t.Fatal("still signing")
	}
}

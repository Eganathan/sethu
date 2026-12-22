package platform

import (
	"strings"
	"testing"
	"time"

	"github.com/Eganathan/sethu/internal/auth"
)

// Removing an artifact leaves nothing of it behind.
func TestRemovingArtifactsDeletesTheirData(t *testing.T) {
	p, _ := testPlatform(t)
	owner, err := auth.RotateOwner(p.Store)
	if err != nil {
		t.Fatal(err)
	}
	h := p.Handler()
	call(h, "PATCH", "/api/v1/settings", owner, `{"announce_channel":"@my_channel"}`)
	call(h, "POST", "/api/v1/announce/templates", owner, `{"name":"Release","text":"out"}`)
	if err := p.Store.AddPost("owner", "hello"); err != nil {
		t.Fatal(err)
	}
	if rec := call(h, "DELETE", "/api/v1/announce", owner, ""); rec.Code != 204 {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	posts, _ := p.Store.LastPost()
	templates, _ := p.Store.PostTemplates()
	n, same, _ := p.Store.PostedToday("hello")
	if p.Defs.Settings().AnnounceChannel != "" || len(posts) != 0 || len(templates) != 0 || n != 0 || same {
		t.Fatalf("left behind: %v %v %d %v", posts, templates, n, same)
	}

	// Ended and expired sessions do not pile up.
	for _, name := range []string{auth.SessionName, auth.TwoFactorName} {
		_, hash := auth.NewAPIKey()
		if err := p.Store.AddSignInRow(name, "", hash); err != nil {
			t.Fatal(err)
		}
	}
	if err := auth.EndTwoFactor(p.Store, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.Store.SweepSessions(auth.SessionName, time.Now()); err != nil {
		t.Fatal(err)
	}
	rows, err := p.Store.ListKeys("")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range rows {
		if strings.HasPrefix(k.Name, "owner-") {
			t.Fatalf("row left: %+v", k)
		}
	}
}

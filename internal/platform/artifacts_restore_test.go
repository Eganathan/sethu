package platform

import (
	"bytes"
	"testing"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/backup"
	"github.com/Eganathan/sethu/internal/definitions"
	"github.com/Eganathan/sethu/internal/store"
)

// A new server given a backup has the artifacts as they were.
func TestArtifactsSurviveARestore(t *testing.T) {
	p, _ := testPlatform(t)
	owner, err := auth.RotateOwner(p.Store)
	if err != nil {
		t.Fatal(err)
	}
	h := p.Handler()
	call(h, "PATCH", "/api/v1/settings", owner, `{"announce_channel":"@my_channel","telegram_token":"123456:test-token-abc"}`)
	call(h, "POST", "/api/v1/announce/templates", owner, `{"name":"Release","text":"out"}`)
	_ = p.Store.AddPost("owner", "hello")
	_, hash := auth.NewAPIKey()
	_ = p.Store.CreateKey(store.APIKey{Name: auth.TwoFactorName, KeyHash: hash, Addresses: "424242"})

	// Smriti: the repository, its token and an agent's key.
	s := p.Defs.Settings()
	s.SmritiRepo = "me/memory"
	if err := p.Defs.SetSettings(s); err != nil {
		t.Fatal(err)
	}
	_ = p.Defs.SetNamedSecret(smritiToken, "test-token")
	_, agentHash := auth.NewAPIKey()
	_ = p.Store.CreateKey(store.APIKey{Name: "agent", Scopes: "smriti.read", KeyHash: agentHash})

	var out bytes.Buffer
	if err := p.writeBackup(&out); err != nil {
		t.Fatal(err)
	}
	if got := backup.MadeBy(out.Bytes(), ""); got != Version {
		t.Fatalf("made by %q, want %q", got, Version)
	}
	dir := t.TempDir()
	if _, err := backup.Restore(out.Bytes(), "", dir, "sethu.db"); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir + "/sethu.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	defs, err := definitions.Open(dir, p.Cfg)
	if err != nil {
		t.Fatal(err)
	}
	templates, _ := st.PostTemplates()
	posts, _ := st.LastPost()
	on, _ := st.LiveKeys(auth.TwoFactorName, "")
	if defs.Settings().AnnounceChannel != "@my_channel" || defs.Secret(telegramToken) == "" || len(templates) != 1 || len(posts) != 1 || on != 1 {
		t.Fatalf("lost: %q %v %v %d", defs.Settings().AnnounceChannel, templates, posts, on)
	}
	agents, _ := st.LiveKeys("agent", "")
	if defs.Settings().SmritiRepo != "me/memory" || defs.Secret(smritiToken) != "test-token" || agents != 1 {
		t.Fatalf("Smriti lost: %q %d", defs.Settings().SmritiRepo, agents)
	}
}

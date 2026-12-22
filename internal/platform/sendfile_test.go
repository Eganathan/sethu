package platform

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/backup"
)

// The upload is streamed, so it must still say how long it is, and arrive whole.
func TestBackupUpload(t *testing.T) {
	p, _ := testPlatform(t)
	var length int64
	var sent []byte
	bot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		length = r.ContentLength
		if f, _, err := r.FormFile("document"); err == nil {
			sent, _ = io.ReadAll(f)
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer bot.Close()
	p.TelegramAPI = bot.URL
	owner, err := auth.RotateOwner(p.Store)
	if err != nil {
		t.Fatal(err)
	}
	h := p.Handler()
	call(h, "PATCH", "/api/v1/settings", owner, `{"telegram_token":"123456:test-token-abc","telegram_chat":"424242","backup_passphrase":"correct horse battery"}`)
	if rec := call(h, "POST", "/api/v1/backup/send", owner, ""); rec.Code != 200 {
		t.Fatalf("send: %d %s", rec.Code, rec.Body)
	}
	if length <= 0 {
		t.Fatalf("the upload did not give its length: %d", length)
	}
	plain, err := backup.Decrypt(sent, "correct horse battery")
	if err != nil || !bytes.HasPrefix(plain, []byte{0x1f, 0x8b}) {
		t.Fatalf("decrypt: %v", err)
	}
}

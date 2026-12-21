package platform

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Eganathan/sethu/internal/auth"
	"github.com/Eganathan/sethu/internal/backup"
	"github.com/Eganathan/sethu/internal/store"
)

func TestRestore(t *testing.T) {
	p, key, as := owner(t)
	as(200, "PUT", "/api/v1/projects/tools/store/a/kept", `{"value":"yes"}`)
	var plain bytes.Buffer
	if err := p.writeBackup(&plain); err != nil {
		t.Fatal(err)
	}
	var sealed bytes.Buffer
	if err := backup.Encrypt(&sealed, plain.Bytes(), "a long enough phrase"); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"plain": plain.Bytes(), "encrypted": sealed.Bytes()} {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "sethu.db"), []byte("what was there"), 0o600)
		_ = os.WriteFile(filepath.Join(dir, "sethu.db-wal"), []byte("stale"), 0o600)
		aside, err := backup.Restore(data, "a long enough phrase", dir, "sethu.db")
		if err != nil {
			t.Fatal(name, err)
		}
		if b, _ := os.ReadFile(filepath.Join(aside, "sethu.db")); string(b) != "what was there" {
			t.Fatal(name, "the old data was not kept")
		}
		if _, err := os.Stat(filepath.Join(dir, "sethu.db-wal")); !os.IsNotExist(err) {
			t.Fatal(name, "a stale log would be replayed over the restored database")
		}
		st, err := store.Open(filepath.Join(dir, "sethu.db"))
		if err != nil {
			t.Fatal(name, err)
		}
		if it, err := st.GetItem("tools", "a", "kept"); err != nil || it.Value != `"yes"` {
			t.Fatal(name, "item not restored", err)
		}
		if _, err := st.KeyByHash(auth.HashKey(key)); err != nil {
			t.Fatal(name, "owner key not restored")
		}
		st.Close()
	}

	// Nothing is touched when the file is wrong in any way.
	evil := func(entry string) []byte {
		var b bytes.Buffer
		zip := gzip.NewWriter(&b)
		w := tar.NewWriter(zip)
		_ = w.WriteHeader(&tar.Header{Name: entry, Mode: 0o600, Size: 1, Typeflag: tar.TypeReg})
		_, _ = w.Write([]byte("x"))
		_ = w.Close()
		_ = zip.Close()
		return b.Bytes()
	}
	for why, c := range map[string]struct {
		data []byte
		pass string
	}{
		"wrong passphrase": {sealed.Bytes(), "not the phrase at all"}, "no passphrase": {sealed.Bytes(), ""},
		"not an archive": {[]byte("hello"), ""}, "cut short": {plain.Bytes()[:200], ""},
		"a path outside": {evil("../escape.db"), ""}, "a strange file": {evil("run.sh"), ""}, "a broken database": {evil("sethu.db"), ""},
	} {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "sethu.db"), []byte("precious"), 0o600)
		if _, err := backup.Restore(c.data, c.pass, dir, "sethu.db"); err == nil {
			t.Fatal(why, "accepted")
		}
		if b, _ := os.ReadFile(filepath.Join(dir, "sethu.db")); string(b) != "precious" {
			t.Fatal(why, "changed the data")
		}
		if left, _ := os.ReadDir(dir); len(left) != 1 || strings.HasPrefix(left[0].Name(), ".") {
			t.Fatal(why, "left files behind")
		}
	}
}

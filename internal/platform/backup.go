package platform

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/Eganathan/sethu/internal/backup"
)

const (
	backupPassphrase = "backup:passphrase"
	backupState      = "$backup" // job_state row holding the last scheduled run
)

// writeBackup writes a .tar.gz of the database and the definition files.
func (p *Platform) writeBackup(w io.Writer) error {
	data := filepath.Dir(p.Cfg.DBPath)
	tmp, err := os.MkdirTemp(data, ".backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	database := filepath.Join(tmp, filepath.Base(p.Cfg.DBPath))
	if err := p.Store.CopyTo(database); err != nil {
		return err
	}
	zip := gzip.NewWriter(w)
	zip.Comment = backup.Comment + Version // which Sethu made it
	archive := tar.NewWriter(zip)
	for _, path := range []string{database, filepath.Join(data, "projects.json"),
		filepath.Join(data, "definitions.json"), filepath.Join(data, "secrets.json")} {
		if err := addFile(archive, path); err != nil {
			return err // the archive is left broken, so it fails to unpack
		}
	}
	for _, name := range p.scripts() {
		if err := addAs(archive, filepath.Join(p.scriptsDir(), name), "scripts/"+name); err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}
	return zip.Close()
}

// addFile adds one file under its own name; a file not there yet is skipped.
func addFile(archive *tar.Writer, path string) error {
	return addAs(archive, path, filepath.Base(path))
}

func addAs(archive *tar.Writer, path, name string) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: info.Size(), ModTime: info.ModTime()}); err != nil {
		return err
	}
	_, err = io.Copy(archive, f)
	return err
}

// backupDue reports whether the schedule calls for a backup now.
func backupDue(every string, last, now time.Time) bool {
	switch every {
	case "weekly":
		return now.Sub(last) >= 7*24*time.Hour-time.Hour
	case "monthly":
		return now.UTC().Year() != last.UTC().Year() || now.UTC().Month() != last.UTC().Month()
	}
	return false
}

// sendBackup sends an encrypted backup to Telegram. Without a passphrase, or
// when the file is too big for a bot, it sends a reminder to download one: an
// unencrypted copy holds every secret and never leaves this way.
func (p *Platform) sendBackup(ctx context.Context) (string, error) {
	pass := p.Defs.Secret(backupPassphrase)
	if pass == "" {
		return "reminder", p.sendMessage(ctx, "", "Sethu: time for a backup. Download one from Settings.", "backup")
	}
	// A big backup is returned to the system once it has gone.
	defer debug.FreeOSMemory()
	plain, err := p.backupUnder(telegramLimit)
	if errors.Is(err, errTooBig) {
		return "reminder", p.sendMessage(ctx, "", "Sethu: the backup is too big for Telegram. Download it from Settings.", "backup")
	}
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p.Cfg.DBPath), ".backup-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	err = backup.EncryptInPlace(tmp, plain, pass)
	plain = nil // the upload reads the file
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	name := "sethu-backup-" + time.Now().UTC().Format("20060102") + ".tar.gz.enc"
	return "sent", p.sendFile(ctx, tmp.Name(), name, "Sethu backup, encrypted. Open it with: sethu backup decrypt")
}

var errTooBig = errors.New("the backup is too big")

// capped stops a file from growing past a limit.
type capped struct {
	w    io.Writer
	left int
	over bool
}

func (c *capped) Write(b []byte) (int, error) {
	if len(b) > c.left {
		c.over = true
		return 0, io.ErrShortWrite
	}
	c.left -= len(b)
	return c.w.Write(b)
}

// backupUnder writes the archive to disk first, then reads it into memory of
// exactly its size, with room for what encrypting adds.
func (p *Platform) backupUnder(limit int) ([]byte, error) {
	f, err := os.CreateTemp(filepath.Dir(p.Cfg.DBPath), ".backup-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	out := &capped{w: f, left: limit}
	if err := p.writeBackup(out); err != nil {
		if out.over {
			return nil, errTooBig
		}
		return nil, err
	}
	size := limit - out.left
	plain := make([]byte, size, size+16)
	_, err = f.ReadAt(plain, 0)
	return plain, err
}

// scheduledBackup runs with the daily cleanup.
func (p *Platform) scheduledBackup(ctx context.Context) {
	every := p.Defs.Settings().BackupEvery
	last, _ := p.Store.JobLastFired(backupState)
	if !backupDue(every, last, time.Now()) {
		return
	}
	result, err := p.sendBackup(ctx)
	p.noteBackup(result, err)
	if err != nil {
		p.alert("", "scheduled backup", clip(err.Error(), 300))
	}
	if err == nil {
		_ = p.Store.SetJobLastFired(backupState, time.Now())
	}
}

// noteBackup remembers how the last attempt went, for the health page.
func (p *Platform) noteBackup(result string, err error) {
	if err != nil {
		result = err.Error()
		p.Log.Error("backup", "err", err)
	} else {
		p.Log.Info("backup", "result", result)
	}
	p.lastBackup.Store(&backupNote{At: time.Now().UTC().Format(time.RFC3339), Result: result, Failed: err != nil})
}

type backupNote struct {
	At     string `json:"at"`
	Result string `json:"result"`
	Failed bool   `json:"failed"`
}

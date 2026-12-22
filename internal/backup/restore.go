package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var scriptName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// The files a backup holds besides the database.
var definitionFiles = []string{"projects.json", "definitions.json", "secrets.json"}

const maxFile = 2 << 30

// Restore puts a backup into dir, naming the database dbName. An encrypted
// backup needs its passphrase. What was there is moved aside first, into the
// returned folder, so a restore can itself be undone.
func Restore(data []byte, passphrase, dir, dbName string) (aside string, err error) {
	if bytes.HasPrefix(data, []byte(magic)) {
		if passphrase == "" {
			return "", errors.New("this backup is encrypted: set SETHU_BACKUP_PASSPHRASE")
		}
		if data, err = Decrypt(data, passphrase); err != nil {
			return "", err
		}
	}
	// Unpack beside the data and check it all before touching anything.
	staged, err := os.MkdirTemp(dir, ".restore-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staged)
	names, err := unpack(data, staged, dbName)
	if err != nil {
		return "", err
	}

	aside = filepath.Join(dir, "before-restore-"+time.Now().UTC().Format("20060102-150405"))
	if err := os.Mkdir(aside, 0o700); err != nil {
		return "", err
	}
	old := append([]string{dbName, dbName + "-wal", dbName + "-shm"}, definitionFiles...)
	for _, name := range old {
		err := os.Rename(filepath.Join(dir, name), filepath.Join(aside, name))
		if err != nil && !os.IsNotExist(err) {
			return aside, err
		}
	}
	for _, name := range names {
		target := filepath.Join(dir, name)
		if strings.HasPrefix(name, "scripts/") {
			for _, folder := range []string{filepath.Dir(target), filepath.Join(aside, "scripts")} {
				if err := os.MkdirAll(folder, 0o750); err != nil {
					return aside, err
				}
			}
			if err := os.Rename(target, filepath.Join(aside, name)); err != nil && !os.IsNotExist(err) {
				return aside, err
			}
		}
		if err := os.Rename(filepath.Join(staged, name), target); err != nil {
			return aside, err
		}
	}
	// Run as root, the files must still belong to whoever owns the folder.
	matchOwner(dir, append(names, filepath.Base(aside))...)
	return aside, nil
}

// unpack writes the archive's known files into dir. Anything else in it is
// refused, so an archive cannot write elsewhere.
func unpack(data []byte, dir, dbName string) ([]string, error) {
	zip, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("this is not a Sethu backup (.tar.gz or .tar.gz.enc)")
	}
	var names []string
	database := false
	for archive := tar.NewReader(zip); ; {
		head, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("the backup is damaged: %w", err)
		}
		name := head.Name
		script, isScript := strings.CutPrefix(name, "scripts/")
		mode := os.FileMode(0o600)
		switch {
		case isScript && head.Typeflag == tar.TypeReg && head.Size <= maxFile && scriptName.MatchString(script):
			mode = 0o750
			if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o750); err != nil {
				return nil, err
			}
		case name != filepath.Base(name) || head.Typeflag != tar.TypeReg || head.Size > maxFile:
			return nil, fmt.Errorf("the backup holds something unexpected: %q", head.Name)
		case strings.HasSuffix(name, ".db") && !database:
			name, database = dbName, true
		case !slices.Contains(definitionFiles, name):
			return nil, fmt.Errorf("the backup holds something unexpected: %q", head.Name)
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return nil, err
		}
		_, err = io.CopyN(f, archive, head.Size)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, fmt.Errorf("the backup is damaged: %w", err)
		}
		names = append(names, name)
	}
	if !database {
		return nil, errors.New("the backup has no database")
	}
	head := make([]byte, 16)
	f, err := os.Open(filepath.Join(dir, dbName))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := io.ReadFull(f, head); err != nil || string(head) != "SQLite format 3\x00" {
		return nil, errors.New("the database in the backup is damaged")
	}
	return names, nil
}

// Comment marks, in the archive's header, which version made a backup.
const Comment = "sethu "

// MadeBy is the version of Sethu that wrote a backup, or "" if it cannot be
// told (backups made before versions were recorded).
func MadeBy(data []byte, passphrase string) string {
	if bytes.HasPrefix(data, []byte(magic)) {
		var err error
		if data, err = Decrypt(data, passphrase); err != nil {
			return ""
		}
	}
	zip, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	version, ok := strings.CutPrefix(zip.Comment, Comment)
	if !ok {
		return ""
	}
	return version
}

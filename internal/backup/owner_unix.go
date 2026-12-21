//go:build unix

package backup

import (
	"os"
	"path/filepath"
	"syscall"
)

// matchOwner gives the files to the folder's owner, when run as root.
func matchOwner(dir string, names ...string) {
	if os.Geteuid() != 0 {
		return
	}
	info, err := os.Stat(dir)
	if err != nil {
		return
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return
	}
	for _, name := range names {
		_ = filepath.WalkDir(filepath.Join(dir, name), func(path string, _ os.DirEntry, err error) error {
			if err == nil {
				_ = os.Lchown(path, int(st.Uid), int(st.Gid))
			}
			return nil
		})
	}
}

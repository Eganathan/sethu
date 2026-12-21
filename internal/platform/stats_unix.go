//go:build unix

package platform

import (
	"runtime"
	"syscall"
)

// hostStats reports the disk holding dir, this process's peak memory and the
// CPU time it has used.
func hostStats(dir string) (diskFree, diskTotal, peak int64, cpuSeconds float64) {
	var fs syscall.Statfs_t
	if syscall.Statfs(dir, &fs) == nil {
		diskFree = int64(fs.Bavail) * int64(fs.Bsize)
		diskTotal = int64(fs.Blocks) * int64(fs.Bsize)
	}
	var u syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &u) == nil {
		peak = int64(u.Maxrss)
		if runtime.GOOS != "darwin" {
			peak <<= 10 // Linux counts in KB
		}
		cpuSeconds = float64(u.Utime.Nano()+u.Stime.Nano()) / 1e9
	}
	return
}

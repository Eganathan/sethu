//go:build !unix

package platform

func hostStats(string) (diskFree, diskTotal, peak int64, cpuSeconds float64) { return }

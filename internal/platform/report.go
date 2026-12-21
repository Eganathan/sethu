package platform

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// reportPeriods are how far back each kind of report looks.
var reportPeriods = map[string]struct {
	days  int
	label string
}{
	"day":   {2, "Since yesterday"},
	"week":  {7, "Last 7 days"},
	"month": {31, "Last 31 days"},
}

// size writes bytes the way people read them.
func size(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, i := float64(n), 0
	for v >= 1024 && i < len(units)-1 {
		v, i = v/1024, i+1
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func ago(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d days", int(d.Hours())/24)
	case d >= time.Hour:
		return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%d min", int(d.Minutes()))
}

// zone is the server's time zone, for dates people read.
func (p *Platform) zone() *time.Location {
	if loc, err := time.LoadLocation(p.Defs.Settings().Timezone); err == nil {
		return loc
	}
	return time.UTC
}

// statusReport describes the server now, and what ran over the period.
func (p *Platform) statusReport(period string) (string, error) {
	span, ok := reportPeriods[period]
	if !ok {
		span = reportPeriods["day"]
	}
	p.Flush()
	totals, err := p.Store.Since(time.Now().AddDate(0, 0, 1-span.days))
	if err != nil {
		return "", err
	}
	database, err := p.Store.Size()
	if err != nil {
		return "", err
	}
	mem := readMemory()
	free, total, _, _ := hostStats(filepath.Dir(p.Cfg.DBPath))

	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("Server status, %s", time.Now().In(p.zone()).Format("Mon 2 Jan 15:04"))
	line("Sethu %s, running for %s", Version, ago(time.Since(p.started)))
	line("Memory: Sethu %s", size(mem.InUse))
	if mem.Total > 0 {
		line("Server memory: %s available of %s", size(mem.Available), size(mem.Total))
	}
	if total > 0 {
		line("Disk: %s free of %s (%d%% used)", size(free), size(total), (total-free)*100/total)
	}
	line("Database: %s, %d rows, %d items", size(database.DatabaseBytes), database.Records, database.Items)
	line("")
	line("%s:", span.label)
	line("Events: %d ran, %d failed", totals.Done, totals.Failed)
	for _, f := range totals.Failing {
		line("  %s / %s failed %d times", f.Project, f.Source, f.Failed)
	}
	line("Traffic: %d requests, %s in, %s out", totals.Requests, size(totals.BytesIn), size(totals.BytesOut))
	if note := p.lastBackup.Load(); note != nil {
		line("Last backup: %s (%s)", note.Result, note.At)
	}
	for _, e := range p.Defs.Webhooks() {
		if e.VerifyMode() != "none" && p.secretOf(e) == "" {
			line("Webhook %s has no secret, so it refuses everything.", e.Name)
		}
	}
	return strings.TrimSpace(b.String()), nil
}

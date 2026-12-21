package platform

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Cron is a parsed 5-field cron expression (minute hour day month weekday), UTC.
// Supports *, */n, a, a-b, and comma lists. Deliberately small.
type Cron struct {
	minute, hour, dom, month, dow map[int]bool
	anyDom, anyDow                bool
}

func ParseCron(expr string) (Cron, error) {
	f := strings.Fields(expr)
	if len(f) != 5 {
		return Cron{}, fmt.Errorf("cron %q: want 5 fields", expr)
	}
	ranges := [][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}
	sets := make([]map[int]bool, 5)
	for i, field := range f {
		s, err := parseCronField(field, ranges[i][0], ranges[i][1])
		if err != nil {
			return Cron{}, fmt.Errorf("cron %q field %d: %w", expr, i+1, err)
		}
		sets[i] = s
	}
	if sets[4][7] { // 7 is Sunday too
		sets[4][0] = true
	}
	return Cron{sets[0], sets[1], sets[2], sets[3], sets[4],
		strings.HasPrefix(f[2], "*"), strings.HasPrefix(f[4], "*")}, nil
}

func parseCronField(field string, lo, hi int) (map[int]bool, error) {
	out := map[int]bool{}
	for _, part := range strings.Split(field, ",") {
		step := 1
		if i := strings.Index(part, "/"); i >= 0 {
			n, err := strconv.Atoi(part[i+1:])
			if err != nil || n < 1 {
				return nil, fmt.Errorf("bad step in %q", part)
			}
			step, part = n, part[:i]
		}
		a, b := lo, hi
		if part != "*" {
			if i := strings.Index(part, "-"); i >= 0 {
				var err error
				if a, err = strconv.Atoi(part[:i]); err != nil {
					return nil, err
				}
				if b, err = strconv.Atoi(part[i+1:]); err != nil {
					return nil, err
				}
			} else {
				n, err := strconv.Atoi(part)
				if err != nil {
					return nil, err
				}
				a, b = n, n
			}
		}
		if a < lo || b > hi || a > b {
			return nil, fmt.Errorf("%q out of range %d-%d", part, lo, hi)
		}
		for v := a; v <= b; v += step {
			out[v] = true
		}
	}
	return out, nil
}

// day follows standard cron: when both the day of the month and the weekday
// are restricted, either one is enough.
func (c Cron) day(t time.Time) bool {
	dom, dow := c.dom[t.Day()], c.dow[int(t.Weekday())]
	if !c.anyDom && !c.anyDow {
		return dom || dow
	}
	return dom && dow
}

// Next returns the first fire time strictly after from (minute precision),
// or zero for a schedule that never fires, such as 30 February.
func (c Cron) Next(from time.Time) time.Time {
	t := from.UTC().Truncate(time.Minute).Add(time.Minute)
	for end := t.AddDate(5, 0, 0); t.Before(end); {
		switch {
		case !c.month[int(t.Month())] || !c.day(t):
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, time.UTC)
		case !c.hour[t.Hour()]:
			t = t.Truncate(time.Hour).Add(time.Hour)
		case !c.minute[t.Minute()]:
			t = t.Add(time.Minute)
		default:
			return t
		}
	}
	return time.Time{}
}

// Missed reports whether a fire time fell in (last, now].
func (c Cron) Missed(last, now time.Time) bool {
	n := c.Next(last)
	return !n.IsZero() && !n.After(now)
}

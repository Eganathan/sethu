package platform

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Cron is a parsed 5-field cron expression (minute hour day month weekday), UTC.
// Supports *, */n, a, a-b, and comma lists. Deliberately small.
type Cron struct{ minute, hour, dom, month, dow map[int]bool }

func ParseCron(expr string) (Cron, error) {
	f := strings.Fields(expr)
	if len(f) != 5 {
		return Cron{}, fmt.Errorf("cron %q: want 5 fields", expr)
	}
	ranges := [][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 6}}
	sets := make([]map[int]bool, 5)
	for i, field := range f {
		s, err := parseCronField(field, ranges[i][0], ranges[i][1])
		if err != nil {
			return Cron{}, fmt.Errorf("cron %q field %d: %w", expr, i+1, err)
		}
		sets[i] = s
	}
	return Cron{sets[0], sets[1], sets[2], sets[3], sets[4]}, nil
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

func (c Cron) matches(t time.Time) bool {
	t = t.UTC()
	return c.minute[t.Minute()] && c.hour[t.Hour()] && c.dom[t.Day()] &&
		c.month[int(t.Month())] && c.dow[int(t.Weekday())]
}

// Next returns the first fire time strictly after from (minute precision).
func (c Cron) Next(from time.Time) time.Time {
	t := from.UTC().Truncate(time.Minute).Add(time.Minute)
	for i := 0; i < 366*24*60; i++ {
		if c.matches(t) {
			return t
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}
}

// Missed reports whether a fire time fell in (last, now].
func (c Cron) Missed(last, now time.Time) bool {
	n := c.Next(last)
	return !n.IsZero() && !n.After(now)
}

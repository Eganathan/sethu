package platform

import (
	"testing"
	"time"
)

func TestScheduleInATimeZone(t *testing.T) {
	from := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC) // Monday, 05:30 in India
	for _, c := range []struct {
		expr, zone string
		want       time.Time
	}{
		{"0 11 * * *", "Asia/Kolkata", time.Date(2026, 12, 21, 5, 30, 0, 0, time.UTC)},
		{"0 11 * * *", "", time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)},
		{"0 0 * * 2", "Asia/Kolkata", time.Date(2026, 12, 21, 18, 30, 0, 0, time.UTC)}, // Tuesday there
		{"0 9 1 * *", "Asia/Kolkata", time.Date(2027, 1, 1, 3, 30, 0, 0, time.UTC)},
	} {
		s, err := parseSchedule(c.expr, c.zone)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Next(from); !got.Equal(c.want) {
			t.Fatalf("%s %s: %v want %v", c.expr, c.zone, got, c.want)
		}
	}
	// A wall time that does not exist on the night clocks go forward still
	// gives a later run, and the search never loops.
	s, err := parseSchedule("30 2 * * *", "Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2027, 3, 27, 12, 0, 0, 0, time.UTC)
	for range 3 {
		next := s.Next(at)
		if !next.After(at) {
			t.Fatalf("did not move forward from %v: %v", at, next)
		}
		at = next
	}
	if _, err := parseSchedule("0 9 * * *", "Mars/Olympus"); err == nil {
		t.Fatal("unknown zone accepted")
	}
}

func TestJobsKeepTheirZone(t *testing.T) {
	_, _, as := owner(t)
	as(422, "PATCH", "/api/v1/settings", `{"timezone":"Nowhere/City"}`)
	as(200, "PATCH", "/api/v1/settings", `{"timezone":"Asia/Kolkata"}`)
	made := as(201, "POST", "/api/v1/projects/tools/jobs", `{"id":"morning","schedule":"0 11 * * *"}`)
	if made["timezone"] != "Asia/Kolkata" {
		t.Fatalf("zone: %v", made)
	}
	as(200, "PATCH", "/api/v1/settings", `{"timezone":""}`)
	if got := as(200, "PATCH", "/api/v1/projects/tools/jobs/morning", `{"paused":false}`); got["timezone"] != "Asia/Kolkata" {
		t.Fatalf("the setting moved an existing job: %v", got)
	}
	run := as(202, "POST", "/api/v1/jobs/morning/run", "")
	if ev := as(200, "GET", "/api/v1/events/"+run["id"].(string), ""); ev["source"] != "morning" {
		t.Fatalf("the run cannot be read back: %v", ev)
	}
}

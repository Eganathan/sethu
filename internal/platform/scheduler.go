package platform

import (
	"context"
	"time"

	"github.com/Eganathan/sethu/internal/config"
	"github.com/Eganathan/sethu/internal/store"
)

// scheduler fires due jobs as time events in the same log and queue, and runs
// the daily cleanup. It sleeps until whichever comes first, or until a job is
// edited.
func (p *Platform) scheduler(ctx context.Context) {
	// Missed-run policy after downtime.
	for _, j := range p.Defs.Jobs() {
		c, err := parseSchedule(j.Schedule, j.Timezone)
		if err != nil || j.Paused || j.MissedRun != "catch_up" {
			continue
		}
		if last, ok := p.Store.JobLastFired(j.ID); ok && c.Missed(last, time.Now()) {
			p.fire(j, "cron")
		}
	}
	p.maintain(ctx)
	cleanup := nextCleanup(time.Now())
	for {
		now := time.Now()
		next := cleanup
		due := map[string]time.Time{}
		for _, j := range p.Defs.Jobs() {
			if j.Paused {
				continue
			}
			c, err := parseSchedule(j.Schedule, j.Timezone)
			if err != nil {
				p.Log.Error("bad cron", "job", j.ID, "err", err)
				continue
			}
			if at := c.Next(now); !at.IsZero() {
				due[j.ID] = at
				if at.Before(next) {
					next = at
				}
			}
		}
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-p.Defs.Changed():
			timer.Stop()
		case <-timer.C:
		}
		now = time.Now()
		for id, at := range due {
			if at.After(now) {
				continue
			}
			if j, ok := p.Defs.Job(id); ok && !j.Paused {
				p.fire(j, "cron")
			}
		}
		if !cleanup.After(now) {
			p.maintain(ctx)
			cleanup = nextCleanup(now)
		}
	}
}

// nextCleanup is the next 03:00 UTC.
func nextCleanup(from time.Time) time.Time {
	t := from.UTC()
	at := time.Date(t.Year(), t.Month(), t.Day(), 3, 0, 0, 0, time.UTC)
	if !at.After(t) {
		at = at.AddDate(0, 0, 1)
	}
	return at
}

// maintain frees expired items, drops events past their keeping time and
// writes down the traffic counted so far.
func (p *Platform) maintain(ctx context.Context) {
	p.scheduledBackup(ctx)
	p.smritiSweep(ctx)
	items, err := p.Store.DeleteExpired()
	if err != nil {
		p.Log.Error("cleanup items", "err", err)
	}
	var events int64
	if days := p.Defs.Settings().EventDays; days > 0 {
		if events, err = p.Store.PurgeEvents(time.Now().AddDate(0, 0, -days)); err != nil {
			p.Log.Error("cleanup events", "err", err)
		}
	}
	p.Flush()
	if err := p.Store.ForgetDays(time.Now().AddDate(0, 0, -62)); err != nil {
		p.Log.Error("cleanup days", "err", err)
	}
	if err := p.Store.Compact(); err != nil {
		p.Log.Error("compact", "err", err)
	}
	if items+events > 0 {
		p.Log.Info("cleanup", "expired_items", items, "old_events", events)
	}
}

func (p *Platform) fire(job config.Job, kind string) string {
	ev, _, err := p.Store.AppendEvent(store.Event{
		Project: job.Project, Type: kind, Source: job.ID,
		Payload: `{"job":"` + job.ID + `"}`,
	})
	if err != nil {
		p.Log.Error("fire", "job", job.ID, "err", err)
		return ""
	}
	_ = p.Store.SetJobLastFired(job.ID, time.Now())
	p.Wake()
	return ev.ID
}

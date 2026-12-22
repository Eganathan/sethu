package store

import "time"

// Small per-day totals, so a weekly or monthly report does not depend on
// events that have since been cleared away.

func dayOf(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// CountOutcome records that a source's event finished or gave up today.
func (s *Store) CountOutcome(project, source string, failed bool) error {
	done, dead := 1, 0
	if failed {
		done, dead = 0, 1
	}
	_, err := s.db.Exec(`INSERT INTO daily(day,project,source,done,failed) VALUES(?,?,?,?,?)
		ON CONFLICT(day,project,source) DO UPDATE SET done=done+excluded.done, failed=failed+excluded.failed`,
		dayOf(time.Now()), project, source, done, dead)
	return err
}

type Failing struct {
	Project, Source string
	Failed          int
}

type Period struct {
	Done, Failed      int
	Requests          int64
	BytesIn, BytesOut int64
	Failing           []Failing // the worst five
}

// Since totals the days from a day onwards.
func (s *Store) Since(from time.Time) (Period, error) {
	var p Period
	day := dayOf(from)
	err := s.db.QueryRow(`SELECT COALESCE(SUM(done),0), COALESCE(SUM(failed),0) FROM daily WHERE day>=?`, day).Scan(&p.Done, &p.Failed)
	if err != nil {
		return p, err
	}
	err = s.db.QueryRow(`SELECT COALESCE(SUM(requests),0), COALESCE(SUM(bytes_in),0), COALESCE(SUM(bytes_out),0)
		FROM daily_traffic WHERE day>=?`, day).Scan(&p.Requests, &p.BytesIn, &p.BytesOut)
	if err != nil {
		return p, err
	}
	rows, err := s.db.Query(`SELECT project, source, SUM(failed) AS n FROM daily WHERE day>=? AND failed>0
		GROUP BY project, source ORDER BY n DESC, project, source LIMIT 5`, day)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var f Failing
		if err := rows.Scan(&f.Project, &f.Source, &f.Failed); err != nil {
			return p, err
		}
		p.Failing = append(p.Failing, f)
	}
	return p, rows.Err()
}

// ForgetDays drops per-day totals older than before.
func (s *Store) ForgetDays(before time.Time) error {
	if _, err := s.db.Exec(`DELETE FROM daily WHERE day<?`, dayOf(before)); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM daily_traffic WHERE day<?`, dayOf(before))
	return err
}

// SetOutput keeps what running an event produced.
func (s *Store) SetOutput(id, output string) error {
	_, err := s.db.Exec(`UPDATE events SET output=? WHERE id=?`, output, id)
	return err
}

// LastPayload is what a webhook most recently received, or "".
func (s *Store) LastPayload(project, source string) (string, error) {
	var payload string
	err := s.db.QueryRow(`SELECT COALESCE((SELECT payload FROM events
		WHERE project=? AND source=? AND type='webhook' ORDER BY seq DESC LIMIT 1),'')`, project, source).Scan(&payload)
	return payload, err
}

// AICallsToday is how many model calls have been counted today.
func (s *Store) AICallsToday() (n int) {
	_ = s.db.QueryRow(`SELECT calls FROM daily_ai WHERE day=?`, dayOf(time.Now())).Scan(&n)
	return n
}

// TakeAICall counts one model call today, unless the limit is already reached.
func (s *Store) TakeAICall(limit int) (bool, error) {
	res, err := s.db.Exec(`INSERT INTO daily_ai(day,calls) VALUES(?,1)
		ON CONFLICT(day) DO UPDATE SET calls=calls+1 WHERE calls<?`, dayOf(time.Now()), limit)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

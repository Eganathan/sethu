// Package store is the SQLite data layer. One file, WAL mode; the rest of
// the platform talks to this interface-shaped API so storage can change
// without changing the contract (Table Spec TP10).
//
// Table decisions (qref Table Spec): snake_case names; opaque random IDs,
// never reused (T-7); system fields id/created_at/updated_at/revision owned
// by the platform (T-6); RFC 3339 UTC timestamps (T-8); bounded JSON payload
// (T-12); sensitive fields (key hashes) never logged or searchable (T-15);
// one write to one record is all-or-nothing (T-34); a write is acknowledged
// only after commit (T-39).
package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // pure-Go driver: single static binary, no CGO
)

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("conflict")

type Event struct {
	ID             string `json:"id"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
	Revision       int    `json:"revision"`
	Project        string `json:"project"`
	Type           string `json:"type"` // webhook | cron | manual
	Source         string `json:"source"`
	Status         string `json:"status"` // pending | running | done | dead
	Payload        string `json:"payload,omitempty"`
	IdempotencyKey string `json:"-"`
	BodyHash       string `json:"-"`
	Attempts       int    `json:"attempts"`
	NextAttemptAt  string `json:"next_attempt_at,omitempty"`
	LastError      string `json:"last_error,omitempty"`
	Seq            int64  `json:"-"`
}

type APIKey struct {
	ID        string
	Name      string
	Project   string
	Scopes    string // comma-separated
	KeyHash   string
	CreatedAt string
	RevokedAt string
}

type Store struct{ db *sql.DB }

func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// Open opens (creating if needed) the database and runs migrations.
// Migrations are idempotent: running them twice changes nothing.
func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // single writer queue; bounded workers claim via UPDATE
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

var migrations = []string{
	`CREATE TABLE IF NOT EXISTS events (
		seq INTEGER PRIMARY KEY AUTOINCREMENT,
		id TEXT NOT NULL UNIQUE,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		revision INTEGER NOT NULL DEFAULT 1,
		project TEXT NOT NULL,
		type TEXT NOT NULL CHECK (type IN ('webhook','cron','manual')),
		source TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','running','done','dead')),
		payload TEXT NOT NULL DEFAULT '',
		idempotency_key TEXT NOT NULL DEFAULT '',
		body_hash TEXT NOT NULL DEFAULT '',
		attempts INTEGER NOT NULL DEFAULT 0,
		next_attempt_at TEXT NOT NULL DEFAULT '',
		last_error TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS events_idempotency
		ON events(source, idempotency_key) WHERE idempotency_key <> ''`,
	`CREATE INDEX IF NOT EXISTS events_queue ON events(status, next_attempt_at, seq)`,
	`CREATE TABLE IF NOT EXISTS api_keys (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		project TEXT NOT NULL,
		scopes TEXT NOT NULL,
		key_hash TEXT NOT NULL UNIQUE,
		created_at TEXT NOT NULL,
		revoked_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS job_state (
		job_id TEXT PRIMARY KEY,
		last_fired_at TEXT NOT NULL DEFAULT ''
	)`,
}

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	for i, stmt := range migrations {
		v := i + 1
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=?`, v).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(stmt); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", v, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(?,?)`, v, now()); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// AppendEvent inserts an event. With an idempotency key, a repeat of the
// same source+key returns the original event (created=false); the same key
// with a different body is ErrConflict (REST spec R-25, R-26).
func (s *Store) AppendEvent(e Event) (Event, bool, error) {
	e.ID = NewID()
	e.CreatedAt, e.UpdatedAt = now(), now()
	e.Revision, e.Status = 1, "pending"
	_, err := s.db.Exec(`INSERT INTO events
		(id,created_at,updated_at,revision,project,type,source,status,payload,idempotency_key,body_hash)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		e.ID, e.CreatedAt, e.UpdatedAt, e.Revision, e.Project, e.Type, e.Source, e.Status,
		e.Payload, e.IdempotencyKey, e.BodyHash)
	if err == nil {
		return e, true, nil
	}
	if e.IdempotencyKey == "" {
		return e, false, err
	}
	existing, gerr := s.eventByIdempotency(e.Source, e.IdempotencyKey)
	if gerr != nil {
		return e, false, err
	}
	if existing.BodyHash != e.BodyHash {
		return existing, false, ErrConflict
	}
	return existing, false, nil
}

const eventCols = `seq,id,created_at,updated_at,revision,project,type,source,status,payload,idempotency_key,body_hash,attempts,next_attempt_at,last_error`

func scanEvent(row interface{ Scan(...any) error }) (Event, error) {
	var e Event
	err := row.Scan(&e.Seq, &e.ID, &e.CreatedAt, &e.UpdatedAt, &e.Revision, &e.Project,
		&e.Type, &e.Source, &e.Status, &e.Payload, &e.IdempotencyKey, &e.BodyHash,
		&e.Attempts, &e.NextAttemptAt, &e.LastError)
	return e, err
}

func (s *Store) eventByIdempotency(source, key string) (Event, error) {
	e, err := scanEvent(s.db.QueryRow(`SELECT `+eventCols+` FROM events WHERE source=? AND idempotency_key=?`, source, key))
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

func (s *Store) EventByID(id string) (Event, error) {
	e, err := scanEvent(s.db.QueryRow(`SELECT `+eventCols+` FROM events WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

// ClaimNext atomically claims the oldest due pending event.
func (s *Store) ClaimNext() (Event, bool, error) {
	row := s.db.QueryRow(`UPDATE events SET status='running', updated_at=?, revision=revision+1
		WHERE seq = (SELECT seq FROM events WHERE status='pending'
			AND (next_attempt_at='' OR next_attempt_at<=?)
			ORDER BY seq LIMIT 1)
		RETURNING `+eventCols, now(), now())
	e, err := scanEvent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return e, false, nil
	}
	return e, err == nil, err
}

func (s *Store) Complete(id string) error {
	_, err := s.db.Exec(`UPDATE events SET status='done', updated_at=?, revision=revision+1, last_error='' WHERE id=?`, now(), id)
	return err
}

// Fail records a failed attempt: retry with backoff, or dead-letter.
func (s *Store) Fail(id string, attempts, maxAttempts int, cause string) (dead bool, err error) {
	attempts++
	if attempts >= maxAttempts {
		_, err = s.db.Exec(`UPDATE events SET status='dead', attempts=?, last_error=?, updated_at=?, revision=revision+1 WHERE id=?`,
			attempts, cause, now(), id)
		return true, err
	}
	backoff := time.Duration(1<<min(attempts, 6)) * time.Second // 2s..64s
	next := time.Now().UTC().Add(backoff).Format(time.RFC3339)
	_, err = s.db.Exec(`UPDATE events SET status='pending', attempts=?, last_error=?, next_attempt_at=?, updated_at=?, revision=revision+1 WHERE id=?`,
		attempts, cause, next, now(), id)
	return false, err
}

// Replay returns a done/dead event to pending (idempotency makes it safe).
func (s *Store) Replay(id string) error {
	res, err := s.db.Exec(`UPDATE events SET status='pending', attempts=0, next_attempt_at='', updated_at=?, revision=revision+1 WHERE id=? AND status IN ('done','dead')`, now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type EventFilter struct{ Project, Type, Status string }

// ListEvents pages newest-first. afterSeq/snapshotSeq implement honest
// paging: the cursor pins the snapshot; newer rows do not leak in (R-18).
func (s *Store) ListEvents(f EventFilter, afterSeq, snapshotSeq int64, limit int) ([]Event, int64, error) {
	if snapshotSeq == 0 {
		_ = s.db.QueryRow(`SELECT COALESCE(MAX(seq),0) FROM events`).Scan(&snapshotSeq)
	}
	q := `SELECT ` + eventCols + ` FROM events WHERE seq<=?`
	args := []any{snapshotSeq}
	if afterSeq > 0 {
		q += ` AND seq<?`
		args = append(args, afterSeq)
	}
	if f.Project != "" {
		q += ` AND project=?`
		args = append(args, f.Project)
	}
	if f.Type != "" {
		q += ` AND type=?`
		args = append(args, f.Type)
	}
	if f.Status != "" {
		q += ` AND status=?`
		args = append(args, f.Status)
	}
	q += ` ORDER BY seq DESC LIMIT ?` // fixed tie-break: seq (R-21)
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, snapshotSeq, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, snapshotSeq, err
		}
		out = append(out, e)
	}
	return out, snapshotSeq, rows.Err()
}

func (s *Store) Counts() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM events GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{"pending": 0, "running": 0, "done": 0, "dead": 0}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

func (s *Store) CreateKey(k APIKey) error {
	k.ID, k.CreatedAt = NewID(), now()
	_, err := s.db.Exec(`INSERT INTO api_keys(id,name,project,scopes,key_hash,created_at) VALUES(?,?,?,?,?,?)`,
		k.ID, k.Name, k.Project, k.Scopes, k.KeyHash, k.CreatedAt)
	return err
}

func (s *Store) KeyByHash(hash string) (APIKey, error) {
	var k APIKey
	err := s.db.QueryRow(`SELECT id,name,project,scopes,key_hash,created_at,revoked_at FROM api_keys WHERE key_hash=?`, hash).
		Scan(&k.ID, &k.Name, &k.Project, &k.Scopes, &k.KeyHash, &k.CreatedAt, &k.RevokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return k, ErrNotFound
	}
	return k, err
}

func (s *Store) RevokeKey(id string) error {
	res, err := s.db.Exec(`UPDATE api_keys SET revoked_at=? WHERE id=? AND revoked_at=''`, now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) JobLastFired(jobID string) (time.Time, bool) {
	var v string
	err := s.db.QueryRow(`SELECT last_fired_at FROM job_state WHERE job_id=?`, jobID).Scan(&v)
	if err != nil || v == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, v)
	return t, err == nil
}

func (s *Store) SetJobLastFired(jobID string, t time.Time) error {
	_, err := s.db.Exec(`INSERT INTO job_state(job_id,last_fired_at) VALUES(?,?)
		ON CONFLICT(job_id) DO UPDATE SET last_fired_at=excluded.last_fired_at`,
		jobID, t.UTC().Format(time.RFC3339))
	return err
}

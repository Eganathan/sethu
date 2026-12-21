package store

import (
	"database/sql"
	"errors"
	"time"
)

var ErrQuota = errors.New("the project's store is full")

// --- keys ---

// ListKeys returns a project's keys, newest first, without their hashes.
func (s *Store) ListKeys(project string) ([]APIKey, error) {
	rows, err := s.db.Query(`SELECT id,name,project,scopes,created_at,revoked_at,addresses FROM api_keys
		WHERE project=? ORDER BY revoked_at<>'', created_at DESC`, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIKey{}
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.Name, &k.Project, &k.Scopes, &k.CreatedAt, &k.RevokedAt, &k.Addresses); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RevokeProjectKey revokes a key only if it belongs to the project.
func (s *Store) RevokeProjectKey(id, project string) error {
	res, err := s.db.Exec(`UPDATE api_keys SET revoked_at=? WHERE id=? AND project=? AND revoked_at=''`, now(), id, project)
	return affected(res, err)
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- events ---

// DeleteEvent removes a finished event.
func (s *Store) DeleteEvent(id string) error {
	res, err := s.db.Exec(`DELETE FROM events WHERE id=? AND status IN ('done','dead')`, id)
	return affected(res, err)
}

// PurgeEvents removes finished events older than the cutoff.
func (s *Store) PurgeEvents(before time.Time) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM events WHERE status IN ('done','dead') AND created_at<?`,
		before.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// TrimEvents keeps a project's newest finished events, at most keep of them
// and maxBytes of payload, and deletes the rest.
func (s *Store) TrimEvents(project string, keep int, maxBytes int64) error {
	_, err := s.db.Exec(`DELETE FROM events WHERE seq IN (
		SELECT seq FROM (
			SELECT seq, ROW_NUMBER() OVER newest AS n, SUM(length(CAST(payload AS BLOB))+length(CAST(output AS BLOB))) OVER newest AS total
			FROM events WHERE project=? AND status IN ('done','dead')
			WINDOW newest AS (ORDER BY seq DESC))
		WHERE n>? OR total>?)`, project, keep, maxBytes)
	return err
}

// Compact hands deleted space back to the disk. SQLite keeps freed pages for
// reuse, so the file only shrinks when rewritten: worth it once a quarter of
// it, and at least 1 MB, is empty.
func (s *Store) Compact() error {
	var free, pages, size int64
	err := s.db.QueryRow(`SELECT freelist_count, page_count, page_size
		FROM pragma_freelist_count(), pragma_page_count(), pragma_page_size()`).Scan(&free, &pages, &size)
	if err != nil {
		return err
	}
	if free*size >= 1<<20 && free*4 >= pages {
		if _, err := s.db.Exec(`VACUUM`); err != nil {
			return err
		}
	}
	_, err = s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}

// DeleteProject removes everything a project holds in the database.
func (s *Store) DeleteProject(project string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"events", "items", "records", "api_keys"} {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE project=?`, project); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ForgetJob(id string) error {
	_, err := s.db.Exec(`DELETE FROM job_state WHERE job_id=?`, id)
	return err
}

// --- items: the schemaless store ---

type Item struct {
	Key       string `json:"key"`
	Value     string `json:"-"`
	ExpiresAt int64  `json:"-"` // Unix seconds; 0 never
	UpdatedAt string `json:"updated_at"`
	Revision  int    `json:"revision"`
}

type Collection struct {
	Name  string `json:"name"`
	Items int    `json:"items"`
	Bytes int64  `json:"bytes"`
}

// An expired item is gone at once for every read; cleanup only frees space.
const liveItem = ` AND (expires_at=0 OR expires_at>?)`
const itemBytes = `length(CAST(value AS BLOB))+length(CAST(key AS BLOB))`

// PutItem creates or replaces an item, within the project's quota in bytes.
func (s *Store) PutItem(project, collection, key, value string, expiresAt, quota int64) (Item, error) {
	var it Item
	tx, err := s.db.Begin()
	if err != nil {
		return it, err
	}
	defer tx.Rollback()
	used, err := usedBytes(tx, project, unixNow())
	if err != nil {
		return it, err
	}
	// The item being replaced does not count twice.
	var old int64
	err = tx.QueryRow(`SELECT COALESCE(SUM(`+itemBytes+`),0) FROM items WHERE project=? AND collection=? AND key=?`+liveItem,
		project, collection, key, unixNow()).Scan(&old)
	if err != nil {
		return it, err
	}
	used -= old
	if used+int64(len(value)+len(key)) > quota {
		return it, ErrQuota
	}
	err = tx.QueryRow(`INSERT INTO items(project,collection,key,value,expires_at,updated_at) VALUES(?,?,?,?,?,?)
		ON CONFLICT(project,collection,key) DO UPDATE SET value=excluded.value, expires_at=excluded.expires_at,
			updated_at=excluded.updated_at, revision=items.revision+1
		RETURNING key,value,expires_at,updated_at,revision`,
		project, collection, key, value, expiresAt, now()).Scan(&it.Key, &it.Value, &it.ExpiresAt, &it.UpdatedAt, &it.Revision)
	if err != nil {
		return it, err
	}
	return it, tx.Commit()
}

func (s *Store) GetItem(project, collection, key string) (Item, error) {
	var it Item
	err := s.db.QueryRow(`SELECT key,value,expires_at,updated_at,revision FROM items
		WHERE project=? AND collection=? AND key=?`+liveItem, project, collection, key, time.Now().Unix()).
		Scan(&it.Key, &it.Value, &it.ExpiresAt, &it.UpdatedAt, &it.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return it, ErrNotFound
	}
	return it, err
}

// ListItems returns items in key order after a key, optionally by prefix.
func (s *Store) ListItems(project, collection, prefix, after string, limit int) ([]Item, error) {
	rows, err := s.db.Query(`SELECT key,value,expires_at,updated_at,revision FROM items
		WHERE project=? AND collection=? AND key>? AND substr(key,1,length(?))=?`+liveItem+` ORDER BY key LIMIT ?`,
		project, collection, after, prefix, prefix, time.Now().Unix(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.Key, &it.Value, &it.ExpiresAt, &it.UpdatedAt, &it.Revision); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) Collections(project string) ([]Collection, error) {
	rows, err := s.db.Query(`SELECT collection, COUNT(*), SUM(`+itemBytes+`) FROM items
		WHERE project=?`+liveItem+` GROUP BY collection ORDER BY collection`, project, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Collection{}
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.Name, &c.Items, &c.Bytes); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) DeleteItem(project, collection, key string) error {
	res, err := s.db.Exec(`DELETE FROM items WHERE project=? AND collection=? AND key=?`+liveItem,
		project, collection, key, time.Now().Unix())
	return affected(res, err)
}

func (s *Store) DeleteCollection(project, collection string) error {
	res, err := s.db.Exec(`DELETE FROM items WHERE project=? AND collection=?`, project, collection)
	return affected(res, err)
}

// DeleteExpired frees the space of items past their time.
func (s *Store) DeleteExpired() (int64, error) {
	res, err := s.db.Exec(`DELETE FROM items WHERE expires_at>0 AND expires_at<=?`, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// --- health, usage and backup ---

type Usage struct {
	Month    string `json:"month"`
	Requests int64  `json:"requests"`
	BytesIn  int64  `json:"bytes_in"`
	BytesOut int64  `json:"bytes_out"`
}

func (s *Store) AddUsage(u Usage) error {
	_, err := s.db.Exec(`INSERT INTO usage(month,requests,bytes_in,bytes_out) VALUES(?,?,?,?)
		ON CONFLICT(month) DO UPDATE SET requests=requests+excluded.requests,
			bytes_in=bytes_in+excluded.bytes_in, bytes_out=bytes_out+excluded.bytes_out`,
		u.Month, u.Requests, u.BytesIn, u.BytesOut)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO daily_traffic(day,requests,bytes_in,bytes_out) VALUES(?,?,?,?)
		ON CONFLICT(day) DO UPDATE SET requests=requests+excluded.requests,
			bytes_in=bytes_in+excluded.bytes_in, bytes_out=bytes_out+excluded.bytes_out`,
		dayOf(time.Now()), u.Requests, u.BytesIn, u.BytesOut)
	return err
}

// UsageByMonth returns the last twelve months, newest first.
func (s *Store) UsageByMonth() ([]Usage, error) {
	rows, err := s.db.Query(`SELECT month,requests,bytes_in,bytes_out FROM usage ORDER BY month DESC LIMIT 12`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Usage{}
	for rows.Next() {
		var u Usage
		if err := rows.Scan(&u.Month, &u.Requests, &u.BytesIn, &u.BytesOut); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

type Size struct {
	DatabaseBytes int64  `json:"database_bytes"`
	Records       int64  `json:"records"`
	Items         int64  `json:"items"`
	LiveKeys      int64  `json:"live_keys"`
	OldestWaiting string `json:"oldest_waiting,omitempty"`
}

// Size reads the database, so it also shows that it answers.
func (s *Store) Size() (Size, error) {
	var z Size
	var oldest sql.NullString
	err := s.db.QueryRow(`SELECT
		(SELECT page_count*page_size FROM pragma_page_count(), pragma_page_size()),
		(SELECT COUNT(*) FROM items WHERE expires_at=0 OR expires_at>?),
		(SELECT COUNT(*) FROM api_keys WHERE revoked_at=''),
		(SELECT COUNT(*) FROM records),
		(SELECT MIN(created_at) FROM events WHERE status='pending')`, time.Now().Unix()).
		Scan(&z.DatabaseBytes, &z.Items, &z.LiveKeys, &z.Records, &oldest)
	z.OldestWaiting = oldest.String
	return z, err
}

// CopyTo writes a consistent copy of the database, safe while running.
func (s *Store) CopyTo(path string) error {
	_, err := s.db.Exec(`VACUUM INTO ?`, path)
	return err
}

// Ping checks that the database answers.
func (s *Store) Ping() error {
	var one int
	return s.db.QueryRow(`SELECT 1`).Scan(&one)
}

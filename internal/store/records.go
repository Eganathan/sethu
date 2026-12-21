package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// Record is one row of a declared table. Data is its fields as JSON.
type Record struct {
	ID        string
	Owner     string // the signed-in person who made it; "" for keys
	Data      string
	CreatedAt string
	UpdatedAt string
	Revision  int
}

// Duplicate says which unique field already holds the value.
type Duplicate struct{ Field string }

func (d Duplicate) Error() string { return d.Field + " is already used" }

var ErrStale = errors.New("the record has changed")

const recordCols = `id,owner,data,created_at,updated_at,revision`

func scanRecord(row interface{ Scan(...any) error }) (Record, error) {
	var r Record
	err := row.Scan(&r.ID, &r.Owner, &r.Data, &r.CreatedAt, &r.UpdatedAt, &r.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return r, err
}

// usedBytes is what a project's items and records take, against its quota.
// The database keeps the total as rows change, so this reads one row and the
// few expired items still waiting for cleanup.
func usedBytes(tx *sql.Tx, project string, now int64) (int64, error) {
	var used int64
	err := tx.QueryRow(`SELECT
		COALESCE((SELECT bytes FROM usage_bytes WHERE project=?),0) -
		(SELECT COALESCE(SUM(`+itemBytes+`),0) FROM items WHERE expires_at>0 AND expires_at<=? AND project=?)`,
		project, now, project).Scan(&used)
	return used, err
}

func checkUnique(tx *sql.Tx, project, table, id string, values map[string]any) error {
	for field, value := range values {
		var found int
		err := tx.QueryRow(uniqueQuery(project, table, field), value, id).Scan(&found)
		if err == nil {
			return Duplicate{field}
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return nil
}

func uniqueQuery(project, table, field string) string {
	return `SELECT 1 FROM records WHERE ` + scope(project, table) + ` AND ` + fieldExpr(field, false) + `=? AND id<>? LIMIT 1`
}

// InsertRecord adds a record. With an idempotency key, the same person
// sending the same body again gets the first record back.
func (s *Store) InsertRecord(project, table, owner, data, idem, bodyHash string, unique map[string]any, quota int64) (Record, bool, error) {
	var r Record
	tx, err := s.db.Begin()
	if err != nil {
		return r, false, err
	}
	defer tx.Rollback()
	if idem != "" {
		var hash string
		err := tx.QueryRow(`SELECT `+recordCols+`,body_hash FROM records WHERE project=? AND tbl=? AND owner=? AND idem=?`,
			project, table, owner, idem).Scan(&r.ID, &r.Owner, &r.Data, &r.CreatedAt, &r.UpdatedAt, &r.Revision, &hash)
		switch {
		case err == nil && hash != bodyHash:
			return r, false, ErrConflict
		case err == nil:
			return r, false, nil
		case !errors.Is(err, sql.ErrNoRows):
			return r, false, err
		}
	}
	used, err := usedBytes(tx, project, unixNow())
	if err != nil {
		return r, false, err
	}
	if used+int64(len(data)) > quota {
		return r, false, ErrQuota
	}
	if err := checkUnique(tx, project, table, "", unique); err != nil {
		return r, false, err
	}
	r, err = scanRecord(tx.QueryRow(`INSERT INTO records(project,tbl,id,owner,data,idem,body_hash,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?) RETURNING `+recordCols,
		project, table, NewID(), owner, data, idem, bodyHash, now(), now()))
	if err != nil {
		return r, false, err
	}
	return r, true, tx.Commit()
}

// GetRecord reads one record; owner, if not nil, hides other people's.
func (s *Store) GetRecord(project, table, id string, owner *string) (Record, error) {
	q, args := `SELECT `+recordCols+` FROM records WHERE project=? AND tbl=? AND id=?`, []any{project, table, id}
	if owner != nil {
		q, args = q+` AND owner=?`, append(args, *owner)
	}
	return scanRecord(s.db.QueryRow(q, args...))
}

// UpdateRecord replaces the data if the record is still at revision.
func (s *Store) UpdateRecord(project, table, id, data string, revision int, unique map[string]any, quota int64) (Record, error) {
	var r Record
	tx, err := s.db.Begin()
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	used, err := usedBytes(tx, project, unixNow())
	if err != nil {
		return r, err
	}
	var old int64
	if err := tx.QueryRow(`SELECT length(CAST(data AS BLOB)) FROM records WHERE id=?`, id).Scan(&old); err != nil {
		return r, ErrNotFound
	}
	if grow := int64(len(data)) - old; grow > 0 && used+grow > quota {
		return r, ErrQuota
	}
	if err := checkUnique(tx, project, table, id, unique); err != nil {
		return r, err
	}
	r, err = scanRecord(tx.QueryRow(`UPDATE records SET data=?, updated_at=?, revision=revision+1
		WHERE project=? AND tbl=? AND id=? AND revision=? RETURNING `+recordCols,
		data, now(), project, table, id, revision))
	if errors.Is(err, ErrNotFound) {
		return r, ErrStale
	}
	if err != nil {
		return r, err
	}
	return r, tx.Commit()
}

func (s *Store) DeleteRecord(project, table, id string, owner *string) error {
	q, args := `DELETE FROM records WHERE project=? AND tbl=? AND id=?`, []any{project, table, id}
	if owner != nil {
		q, args = q+` AND owner=?`, append(args, *owner)
	}
	res, err := s.db.Exec(q, args...)
	return affected(res, err)
}

// RecordQuery lists a table. Field names must already be checked against the
// table's declared fields.
type RecordQuery struct {
	Project, Table string
	Owner          *string
	Equals         map[string]any
	Search         string
	SearchIn       []string
	Sort           string // "" for newest first
	Numeric        bool   // the sort field holds a number written as text
	Desc           bool
	Snapshot       int64 // rows newer than this are left out
	Offset, Limit  int
}

var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// listQuery builds the list statement. "+seq" keeps the snapshot bound from
// steering SQLite away from the index that filters or sorts.
func listQuery(q RecordQuery) (string, []any) {
	where := scope(q.Project, q.Table) + ` AND +seq<=?`
	args := []any{q.Snapshot}
	if q.Owner != nil {
		where, args = where+` AND owner=?`, append(args, *q.Owner)
	}
	for field, value := range q.Equals {
		where, args = where+` AND `+fieldExpr(field, false)+`=?`, append(args, value)
	}
	if q.Search != "" {
		var any []string
		for _, field := range q.SearchIn {
			any = append(any, `json_extract(data,?) LIKE ? ESCAPE '\'`)
			args = append(args, "$."+field, "%"+likeEscape.Replace(q.Search)+"%")
		}
		where += ` AND (` + strings.Join(append(any, "0"), " OR ") + `)`
	}
	order, direction := `seq DESC`, "ASC"
	if q.Desc {
		direction = "DESC"
	}
	if q.Sort != "" {
		order = fieldExpr(q.Sort, q.Numeric) + " " + direction + `, seq ` + direction
	}
	return `SELECT ` + recordCols + ` FROM records WHERE ` + where + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`,
		append(args, q.Limit, q.Offset)
}

func (s *Store) ListRecords(q RecordQuery) ([]Record, int64, error) {
	if q.Snapshot == 0 {
		if err := s.db.QueryRow(`SELECT COALESCE(MAX(seq),0) FROM records`).Scan(&q.Snapshot); err != nil {
			return nil, 0, err
		}
	}
	query, args := listQuery(q)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, q.Snapshot, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return nil, q.Snapshot, err
		}
		out = append(out, r)
	}
	return out, q.Snapshot, rows.Err()
}

// EachRecord calls visit with every record's fields.
func (s *Store) EachRecord(project, table string, visit func(map[string]json.RawMessage)) error {
	rows, err := s.db.Query(`SELECT data FROM records WHERE project=? AND tbl=?`, project, table)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return err
		}
		m := map[string]json.RawMessage{}
		if err := json.Unmarshal([]byte(data), &m); err != nil {
			return err
		}
		visit(m)
	}
	return rows.Err()
}

func (s *Store) CountRecords(project, table string) (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM records WHERE project=? AND tbl=?`, project, table).Scan(&n)
	return n, err
}

func (s *Store) DeleteTable(project, table string) error {
	_, err := s.db.Exec(`DELETE FROM records WHERE project=? AND tbl=?`, project, table)
	return err
}

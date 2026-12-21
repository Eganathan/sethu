package store

import "strings"

// Fields inside a record live in JSON, so an index on one is an index on an
// expression, limited to its table. SQLite uses it only when a query spells
// the expression and the table the same way, as literals: these build both.
// Project and table names are quoted; field names are checked when declared.

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func scope(project, table string) string {
	return "project=" + quote(project) + " AND tbl=" + quote(table)
}

func fieldExpr(field string, numeric bool) string {
	expr := "json_extract(data," + quote("$."+field) + ")"
	if numeric { // a decimal is kept as text but orders as a number
		return "CAST(" + expr + " AS REAL)"
	}
	return expr
}

func ident(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

// Index names one field of a table that is looked up or ordered by.
type Index struct {
	Field   string
	Numeric bool
}

func indexPrefix(project, table string) string { return "field:" + project + ":" + table + ":" }

// SetIndexes makes the table's indexes exactly these.
func (s *Store) SetIndexes(project, table string, wanted []Index) error {
	prefix := indexPrefix(project, table)
	rows, err := s.db.Query(`SELECT name FROM sqlite_master WHERE type='index' AND substr(name,1,length(?))=?`, prefix, prefix)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		have[name] = true
	}
	rows.Close()
	for _, x := range wanted {
		name := prefix + x.Field
		if x.Numeric {
			name += ":number"
		}
		if have[name] {
			delete(have, name)
			continue
		}
		if _, err := s.db.Exec("CREATE INDEX IF NOT EXISTS " + ident(name) + " ON records(project, tbl, " + fieldExpr(x.Field, x.Numeric) +
			") WHERE " + scope(project, table)); err != nil {
			return err
		}
	}
	for name := range have {
		if _, err := s.db.Exec("DROP INDEX " + ident(name)); err != nil {
			return err
		}
	}
	return nil
}

// plan reports how SQLite would run a query; tests use it to hold the indexes
// to their purpose.
func (s *Store) plan(query string, args ...any) (string, error) {
	rows, err := s.db.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			return "", err
		}
		out = append(out, detail)
	}
	return strings.Join(out, "; "), rows.Err()
}

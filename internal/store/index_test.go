package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLookupsUseTheirIndexes(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "i.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := []Index{{Field: "slug"}, {Field: "price", Numeric: true}}
	if err := s.SetIndexes("blog", "posts", want); err != nil {
		t.Fatal(err)
	}
	list := func(q RecordQuery) []any {
		q.Project, q.Table, q.Snapshot, q.Limit = "blog", "posts", 100, 21
		query, args := listQuery(q)
		return append([]any{query}, args...)
	}
	// The statements the server really runs, not look-alikes.
	for _, c := range []struct {
		index string
		stmt  []any
	}{
		{"field:blog:posts:slug", []any{uniqueQuery("blog", "posts", "slug"), "a", "b"}},
		{"field:blog:posts:slug", list(RecordQuery{Sort: "slug", Desc: true})},
		{"field:blog:posts:slug", list(RecordQuery{Sort: "slug"})},
		{"field:blog:posts:slug", list(RecordQuery{Equals: map[string]any{"slug": "a"}})},
		{"field:blog:posts:price:number", list(RecordQuery{Sort: "price", Numeric: true, Desc: true})},
		{"records_table", list(RecordQuery{})},
	} {
		plan, err := s.plan(c.stmt[0].(string), c.stmt[1:]...)
		if err != nil {
			t.Fatal(err)
		}
		sorted := strings.Contains(c.stmt[0].(string), "DESC LIMIT") || strings.Contains(c.stmt[0].(string), "ASC LIMIT")
		if !strings.Contains(plan, c.index) || (sorted && !strings.Contains(c.stmt[0].(string), "')=?") && strings.Contains(plan, "TEMP B-TREE")) {
			t.Fatalf("%s is not used: %s\n%s", c.index, plan, c.stmt[0])
		}
	}
	if err := s.SetIndexes("blog", "posts", want[:1]); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name LIKE 'field:%'`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d indexes left, want 1", n)
	}
}

func TestRunningTotalFollowsTheRows(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "u.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	total := func() (n int64) {
		_ = s.db.QueryRow(`SELECT COALESCE((SELECT bytes FROM usage_bytes WHERE project='p'),0)`).Scan(&n)
		return n
	}
	expect := func(want int64, after string) {
		t.Helper()
		if got := total(); got != want {
			t.Fatalf("after %s: %d want %d", after, got, want)
		}
	}
	rec, _, err := s.InsertRecord("p", "t", "", `{"a":"12"}`, "", "", nil, 1000)
	if err != nil {
		t.Fatal(err)
	}
	expect(10, "insert")
	if _, err := s.UpdateRecord("p", "t", rec.ID, `{"a":"1234"}`, 1, nil, 1000); err != nil {
		t.Fatal(err)
	}
	expect(12, "update")
	for _, value := range []string{`"abc"`, `"abcdef"`} { // an insert, then the same key again
		if _, err := s.PutItem("p", "c", "k", value, 0, 1000); err != nil {
			t.Fatal(err)
		}
	}
	expect(12+9, "items")
	if err := s.DeleteItem("p", "c", "k"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRecord("p", "t", rec.ID, nil); err != nil {
		t.Fatal(err)
	}
	expect(0, "deletes")
}

package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

// Only the last announcement's words are kept. For a day, an earlier one
// leaves its time and a fingerprint, enough for the daily limit and for
// refusing the same words twice.

const printed = "sha256:"

func fingerprint(text string) string {
	sum := sha256.Sum256([]byte(text))
	return printed + hex.EncodeToString(sum[:])
}

// Post is an announcement that went out.
type Post struct {
	At   string `json:"at"`
	By   string `json:"by"`
	Text string `json:"text"`
}

func (s *Store) AddPost(by, text string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	if _, err := tx.Exec(`DELETE FROM posts WHERE at<?`, now.Add(-24*time.Hour).Format(time.RFC3339)); err != nil {
		return err
	}
	var id int64
	var last string
	switch err := tx.QueryRow(`SELECT id,text FROM posts ORDER BY id DESC LIMIT 1`).Scan(&id, &last); {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return err
	default:
		if _, err := tx.Exec(`UPDATE posts SET text=? WHERE id=?`, fingerprint(last), id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO posts(at,by,text) VALUES(?,?,?)`, now.Format(time.RFC3339), by, text); err != nil {
		return err
	}
	return tx.Commit()
}

// LastPost is the latest announcement, if there was one.
func (s *Store) LastPost() ([]Post, error) {
	var p Post
	err := s.db.QueryRow(`SELECT at,by,text FROM posts ORDER BY id DESC LIMIT 1`).Scan(&p.At, &p.By, &p.Text)
	if errors.Is(err, sql.ErrNoRows) {
		return []Post{}, nil
	}
	if err != nil {
		return nil, err
	}
	return []Post{p}, nil
}

// PostedToday counts today's posts, and whether this text went out in the
// last 24 hours.
func (s *Store) PostedToday(text string) (n int, same bool, err error) {
	now := time.Now().UTC()
	err = s.db.QueryRow(`SELECT COUNT(*) FROM posts WHERE at>=?`, dayOf(now)).Scan(&n)
	if err == nil {
		err = s.db.QueryRow(`SELECT COUNT(*)>0 FROM posts WHERE text IN (?,?) AND at>=?`, text, fingerprint(text), now.Add(-24*time.Hour).Format(time.RFC3339)).Scan(&same)
	}
	return n, same, err
}

// PostTemplate is wording saved to use again.
type PostTemplate struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

func (s *Store) PostTemplates() ([]PostTemplate, error) {
	rows, err := s.db.Query(`SELECT name,text FROM post_templates ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PostTemplate{}
	for rows.Next() {
		var t PostTemplate
		if err := rows.Scan(&t.Name, &t.Text); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) SavePostTemplate(name, text string) error {
	_, err := s.db.Exec(`INSERT INTO post_templates(name,text) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET text=excluded.text`, name, text)
	return err
}

func (s *Store) DeletePostTemplate(name string) error {
	res, err := s.db.Exec(`DELETE FROM post_templates WHERE name=?`, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

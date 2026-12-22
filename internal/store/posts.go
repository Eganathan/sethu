package store

import "time"

// Post is an announcement that went out.
type Post struct {
	At   string `json:"at"`
	By   string `json:"by"`
	Text string `json:"text"`
}

func (s *Store) AddPost(by, text string) error {
	_, err := s.db.Exec(`INSERT INTO posts(at,by,text) VALUES(?,?,?)`, time.Now().UTC().Format(time.RFC3339), by, text)
	return err
}

// Posts are the latest announcements, newest first.
func (s *Store) Posts(limit int) ([]Post, error) {
	rows, err := s.db.Query(`SELECT at,by,text FROM posts ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Post{}
	for rows.Next() {
		var p Post
		if err := rows.Scan(&p.At, &p.By, &p.Text); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PostedToday counts today's posts, and whether this text went out in the
// last 24 hours.
func (s *Store) PostedToday(text string) (n int, same bool, err error) {
	now := time.Now().UTC()
	err = s.db.QueryRow(`SELECT COUNT(*) FROM posts WHERE at>=?`, dayOf(now)).Scan(&n)
	if err == nil {
		err = s.db.QueryRow(`SELECT COUNT(*)>0 FROM posts WHERE text=? AND at>=?`, text, now.Add(-24*time.Hour).Format(time.RFC3339)).Scan(&same)
	}
	return n, same, err
}

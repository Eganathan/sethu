package smriti

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

// Issues are where the owner answers from GitHub. The files stay the record.

const label = "smriti"

// Issue is one conversation about an entry.
type Issue struct {
	Number   int    `json:"number"`
	State    string `json:"state"`
	Reason   string `json:"state_reason"`
	Comments int    `json:"comments"`
}

// Comment is what was said on an issue, and by whom.
type Comment struct {
	Body    string    `json:"body"`
	Who     string    `json:"author_association"`
	Created time.Time `json:"created_at"`
}

// OpenIssue starts a conversation and gives its number.
func (r Repo) OpenIssue(ctx context.Context, title, body string) (int, error) {
	var got Issue
	_, err := r.do(ctx, http.MethodPost, "/issues", map[string]any{"title": title, "body": body, "labels": []string{label}}, &got)
	return got.Number, err
}

// Issues lists the latest hundred, the most recently touched first.
func (r Repo) Issues(ctx context.Context) ([]Issue, error) {
	var got []Issue
	_, err := r.do(ctx, http.MethodGet, "/issues?labels="+label+"&state=all&sort=updated&per_page=100", nil, &got)
	return got, err
}

func (r Repo) Comments(ctx context.Context, number int) ([]Comment, error) {
	var got []Comment
	_, err := r.do(ctx, http.MethodGet, "/issues/"+strconv.Itoa(number)+"/comments?per_page=100", nil, &got)
	return got, err
}

// CloseIssue settles one; reason is completed or not_planned.
func (r Repo) CloseIssue(ctx context.Context, number int, reason string) error {
	_, err := r.do(ctx, http.MethodPatch, "/issues/"+strconv.Itoa(number), map[string]string{"state": "closed", "state_reason": reason}, nil)
	return err
}

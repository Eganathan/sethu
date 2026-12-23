package platform

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Eganathan/sethu/internal/smriti"
)

// What waits for the owner is also an issue in the repository, so they can
// answer from GitHub: a comment is a reply, closing as completed says yes (or
// done), closing as not planned says no. Without the Issues permission all
// else still works.

const syncEvery = time.Minute

// unsettled says an entry still waits for the owner.
func unsettled(e smriti.Entry) bool {
	return e.Issue > 0 && (e.State == "proposed" || (e.Kind == "feedback" && e.State == "active"))
}

// smritiAsk opens the issue and notes its number on the entry.
func (p *Platform) smritiAsk(ctx context.Context, repo smriti.Repo, e smriti.Entry) int {
	title := "Feedback from " + e.By
	how := "Comment to reply. Close the issue when it is settled."
	if e.State == "proposed" {
		title = "A preference from " + e.By + " waits for your yes"
		how = "Close as **completed** to say yes, or as **not planned** to say no. Comment to reply."
	}
	body := e.Text
	if e.Said != "" {
		body += "\n\n> " + strings.ReplaceAll(e.Said, "\n", "\n> ")
	}
	number, err := repo.OpenIssue(ctx, title, body+"\n\n---\n"+how)
	if err == nil {
		err = p.smritiEdit(ctx, repo, e.ID, "link", func(list []smriti.Entry, i int) ([]smriti.Entry, error) {
			list[i].Issue = number
			return list, nil
		})
	}
	if err != nil {
		p.Log.Warn("smriti issue", "err", err)
		return 0
	}
	return number
}

// smritiSettled closes the issue of an entry settled in Sethu.
func (p *Platform) smritiSettled(ctx context.Context, repo smriti.Repo, number int, reason string) {
	if err := repo.CloseIssue(ctx, number, reason); err != nil {
		p.Log.Warn("smriti issue", "err", err)
	}
}

// smritiSync brings in what the owner did on GitHub. It is called when memory
// is read, at most once a minute, and costs nothing while nothing waits. A
// failure is logged; the read goes on with what is kept.
func (p *Platform) smritiSync(ctx context.Context, repo smriti.Repo) {
	if !p.smritiSyncing.TryLock() {
		return
	}
	defer p.smritiSyncing.Unlock()
	if time.Since(p.smritiSynced) < syncEvery {
		return
	}
	entries, err := p.readEntries(ctx, repo, []string{"preference", "feedback"})
	if err != nil || !slices.ContainsFunc(entries, unsettled) {
		return
	}
	issues, err := repo.Issues(ctx)
	if err != nil {
		p.Log.Warn("smriti issues", "err", err)
		return
	}
	p.smritiSynced = time.Now()
	for _, e := range entries {
		if !unsettled(e) {
			continue
		}
		at := slices.IndexFunc(issues, func(i smriti.Issue) bool { return i.Number == e.Issue })
		if at < 0 {
			continue
		}
		if err := p.smritiApply(ctx, repo, e, issues[at]); err != nil {
			p.Log.Warn("smriti issue "+strconv.Itoa(e.Issue), "err", err)
		}
	}
}

func (p *Platform) smritiApply(ctx context.Context, repo smriti.Repo, e smriti.Entry, issue smriti.Issue) error {
	var replies []smriti.Reply
	if issue.Comments > 0 {
		comments, err := repo.Comments(ctx, issue.Number)
		if err != nil {
			return err
		}
		for _, c := range comments {
			// Sethu never comments, so the owner's comments are the owner's words.
			if c.Who == "OWNER" && !looksSecret.MatchString(c.Body) {
				replies = append(replies, smriti.Reply{Text: clip(strings.TrimSpace(c.Body), entryLength), At: c.Created})
			}
		}
	}
	closed := issue.State == "closed"
	if !closed && len(replies) == len(e.Replies) {
		return nil
	}
	return p.smritiEdit(ctx, repo, e.ID, "answer", func(list []smriti.Entry, i int) ([]smriti.Entry, error) {
		now := time.Now().UTC().Truncate(time.Second)
		x := &list[i]
		x.Replies, x.Updated = replies, now
		switch {
		case !closed:
		case x.State == "proposed" && issue.Reason == "not_planned":
			x.State = "replaced" // declined: the earlier preference stays
		case x.State == "proposed":
			approve(list, i, now)
		default:
			x.State = "done"
		}
		return list, nil
	})
}

// approve makes a proposal hold, and retires what it replaces.
func approve(list []smriti.Entry, i int, now time.Time) {
	for j := range list {
		if list[j].ID == list[i].Replaces {
			list[j].State, list[j].Updated = "replaced", now
		}
	}
	list[i].State = "active"
}

package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strings"
	"time"

	"github.com/Eganathan/sethu/internal/config"
)

const maxPageBytes = 1 << 20 // how much of a page is searched for its text

// checkPage opens a page and says how it went. It fails when the page answers
// with an error, lacks the expected text or is too slow.
func (p *Platform) checkPage(ctx context.Context, job config.Job) (string, error) {
	limit := time.Duration(job.MaxSeconds) * time.Second
	client := *p.Client
	client.Timeout = max(client.Timeout, limit+time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, job.CallbackURL, nil)
	if err != nil {
		return "", errors.New("that address cannot be opened")
	}
	req.Header.Set("User-Agent", "Sethu-check/"+Version)
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		var u *neturl.Error
		if errors.As(err, &u) {
			err = u.Err // the address may carry a secret
		}
		return "", fmt.Errorf("could not be reached: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes))
	took := time.Since(start)
	result := fmt.Sprintf("%d in %.2f s", resp.StatusCode, took.Seconds())
	switch {
	case resp.StatusCode >= 400:
		return result, fmt.Errorf("answered %d", resp.StatusCode)
	case err != nil:
		return result, errors.New("the page broke off while loading")
	case job.Expect != "" && !strings.Contains(string(body), job.Expect):
		return result, fmt.Errorf("answered %d but the page does not contain %q", resp.StatusCode, clip(job.Expect, 80))
	case limit > 0 && took > limit:
		return result, fmt.Errorf("took %.1f s, over %d s", took.Seconds(), job.MaxSeconds)
	}
	return result, nil
}

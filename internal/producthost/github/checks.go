package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"tada/internal/producthost"
	"tada/internal/producthost/rest"
)

// mostPages of 100 check runs are read.
const mostPages = 20

// source has the ids of a check run. A job is one of GitHub Actions.
type source struct{ run, job int64 }

// ReadsChecks implements producthost.Host.
func (h *Host) ReadsChecks(ctx context.Context, repository string) error {
	_, err := h.tokens.Reader(ctx, repository)
	return err
}

// Checks implements producthost.Host: the check runs of apps, such as GitHub
// Actions, and the older statuses.
func (h *Host) Checks(ctx context.Context, repository, commit string) ([]producthost.Check, error) {
	reader := rest.API{Name: h.Name, Base: h.Base, Git: h.Git, Token: h.tokens.Reader}
	all, err := reader.Statuses(ctx, repository, commit)
	if err != nil {
		return nil, err
	}
	for page := 1; page <= mostPages; page++ {
		var answer struct {
			Runs []struct {
				ID          int64     `json:"id"`
				Name        string    `json:"name"`
				Status      string    `json:"status"`
				Conclusion  string    `json:"conclusion"`
				CompletedAt time.Time `json:"completed_at"`
				Output      struct {
					Title   string `json:"title"`
					Summary string `json:"summary"`
				} `json:"output"`
				App struct {
					Slug string `json:"slug"`
				} `json:"app"`
			} `json:"check_runs"`
		}
		if err := reader.Call(ctx, repository, http.MethodGet, fmt.Sprintf("/commits/%s/check-runs?per_page=100&page=%d", commit, page), nil, &answer); err != nil {
			return nil, err
		}
		for _, r := range answer.Runs {
			// One that somebody cancelled, or that waits for a person, is no fault of the change.
			from := source{run: r.ID}
			if r.App.Slug == "github-actions" { // where a check run is a job, with the same id
				from.job = r.ID
			}
			all = append(all, producthost.Check{Name: r.Name, Ended: r.Status == "completed", Failed: r.Conclusion == "failure" || r.Conclusion == "timed_out", At: r.CompletedAt,
				Text: strings.TrimSpace(r.Output.Title + "\n" + r.Output.Summary), Source: from})
		}
		if len(answer.Runs) < 100 {
			break
		}
	}
	return all, nil
}

// Why implements producthost.Host: the annotations, the step that failed and the
// end of its log. Each of them can be missing.
func (h *Host) Why(ctx context.Context, repository string, check producthost.Check) string {
	var b strings.Builder
	b.WriteString(producthost.Short(check.Text, 2000))
	from, _ := check.Source.(source)
	token, err := h.tokens.Reader(ctx, repository)
	if err != nil || from.run == 0 {
		return b.String()
	}
	get := func(path string, answer any) error {
		return rest.Call(ctx, "token "+token, http.MethodGet, h.Base+"/repos/"+repository+path, nil, answer)
	}
	var notes []struct {
		Path    string `json:"path"`
		Line    int    `json:"start_line"`
		Level   string `json:"annotation_level"`
		Message string `json:"message"`
	}
	if err := get(fmt.Sprintf("/check-runs/%d/annotations?per_page=50", from.run), &notes); err == nil {
		written := 0
		for _, n := range notes {
			if n.Level == "failure" && written < 10 {
				fmt.Fprintf(&b, "\n%s:%d: %s", producthost.Short(n.Path, 200), n.Line, producthost.Short(n.Message, 500))
				written++
			}
		}
	}
	if from.job == 0 {
		return strings.TrimSpace(b.String())
	}
	var job struct {
		Steps []struct {
			Name       string `json:"name"`
			Conclusion string `json:"conclusion"`
		} `json:"steps"`
	}
	if err := get(fmt.Sprintf("/actions/jobs/%d", from.job), &job); err == nil {
		for _, step := range job.Steps {
			if step.Conclusion == "failure" {
				fmt.Fprintf(&b, "\nThe step that failed: %s", producthost.Short(step.Name, 200))
			}
		}
	}
	if log, err := jobLog(ctx, token, fmt.Sprintf("%s/repos/%s/actions/jobs/%d/logs", h.Base, repository, from.job)); err == nil && log != "" {
		b.WriteString("\nThe end of its log:\n" + log)
	}
	return strings.TrimSpace(b.String())
}

const (
	mostLog = 16 << 20 // is read
	logTail = 8000     // characters are kept
)

// logHost are the hosts where GitHub keeps logs. The address comes from GitHub, and
// still no other host gets a request.
var logHost = regexp.MustCompile(`^[a-z0-9.-]+\.(blob\.core\.windows\.net|githubusercontent\.com)$`)

var colours = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// jobLog returns the end of a log. GitHub answers with another address, which has
// its own credential in it and must not get ours.
func jobLog(ctx context.Context, token, address string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "token "+token)
	req.Header.Set("User-Agent", "tada")
	resp, err := rest.Client.Do(req)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	to, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound || to.Scheme != "https" || !logHost.MatchString(to.Hostname()) || to.Port() != "" {
		return "", errors.New("GitHub has no log at an address that tada knows")
	}
	if req, err = http.NewRequestWithContext(ctx, http.MethodGet, to.String(), nil); err != nil {
		return "", err
	}
	if resp, err = rest.Client.Do(req); err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the log: status %d", resp.StatusCode)
	}
	text, err := io.ReadAll(io.LimitReader(resp.Body, mostLog))
	if err != nil {
		return "", err
	}
	return tail(colours.ReplaceAllString(strings.ToValidUTF8(string(text), "\uFFFD"), ""), logTail), nil
}

// tail returns the last characters, from the beginning of a line.
func tail(text string, most int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= most {
		return string(runes)
	}
	text = string(runes[len(runes)-most:])
	if _, rest, found := strings.Cut(text, "\n"); found {
		text = rest
	}
	return text
}

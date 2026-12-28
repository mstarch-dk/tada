package promotion

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// What people and CI say about a pull request, as GitHub or its stand-in has it
// (TASK-21.19). Everything here only reads, except Comment. The texts are of
// outsiders: feedback.go decides which of them count.

// remark is a comment, a comment on a line, or the text of a review.
type remark struct {
	kind, id string
	author   User
	about    string // the file and the line
	text     string
	at       time.Time
}

// The kinds of pull_feedback.
const (
	kindComment  = "comment"
	kindLine     = "line"
	kindReview   = "review"
	kindCheck    = "check"
	kindConflict = "conflict"
)

// mostPages of 50 of one kind are read. What comes after that has to wait for a person.
const mostPages = 20

type apiRemark struct {
	ID          int64     `json:"id"`
	User        User      `json:"user"`
	Body        string    `json:"body"`
	State       string    `json:"state"`
	Path        string    `json:"path"`
	Line        int       `json:"line"`
	Original    int       `json:"original_line"`
	Position    int       `json:"position"` // the line, at the stand-in
	Hunk        string    `json:"diff_hunk"`
	CreatedAt   time.Time `json:"created_at"`
	SubmittedAt time.Time `json:"submitted_at"`
}

// remarks returns everything that is written on a pull request, except its own text.
func (g GitHub) remarks(ctx context.Context, repository string, number int32) (all []remark, err error) {
	add := func(kind string, from []apiRemark) {
		for _, c := range from {
			if strings.TrimSpace(c.Body) == "" || strings.EqualFold(c.State, "PENDING") { // of a review that is not sent
				continue
			}
			r := remark{kind: kind, id: fmt.Sprint(c.ID), author: c.User, text: c.Body, at: c.CreatedAt}
			if r.at.IsZero() {
				r.at = c.SubmittedAt
			}
			if kind == kindLine {
				r.about = c.where(g.standIn())
			}
			all = append(all, r)
		}
	}
	comments, err := pages(func(page string, answer *[]apiRemark) error {
		return g.call(ctx, repository, http.MethodGet, fmt.Sprintf("/issues/%d/comments%s", number, page), nil, answer)
	})
	if err != nil {
		return nil, err
	}
	add(kindComment, comments)
	reviews, err := pages(func(page string, answer *[]apiRemark) error {
		return g.reviews(ctx, repository, number, page, answer)
	})
	if err != nil {
		return nil, err
	}
	add(kindReview, reviews)
	if g.standIn() { // which has the comments on lines only below their reviews
		for _, review := range reviews {
			var lines []apiRemark
			if err := g.reviews(ctx, repository, number, fmt.Sprintf("/%d/comments", review.ID), &lines); err != nil {
				return nil, err
			}
			if !strings.EqualFold(review.State, "PENDING") {
				add(kindLine, lines)
			}
		}
		return all, nil
	}
	lines, err := pages(func(page string, answer *[]apiRemark) error {
		return g.call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d/comments%s", number, page), nil, answer)
	})
	add(kindLine, lines)
	return all, err
}

// where says which line a comment is about, with that line as it was: a newer
// commit can have moved it.
func (c apiRemark) where(standIn bool) string {
	at := cmp.Or(c.Line, c.Original)
	if standIn {
		at = c.Position
	}
	about := c.Path
	if at > 0 {
		about = fmt.Sprintf("%s:%d", about, at)
	}
	hunk := strings.Split(strings.TrimRight(c.Hunk, "\n"), "\n")
	if line := strings.TrimSpace(strings.TrimLeft(hunk[len(hunk)-1], "+- ")); line != "" {
		about += ", at the line: " + line
	}
	return shorten(about, 900)
}

// reviews only reads. It is the one place in tada that has this address, and
// TestNothingMerges knows its line: with POST, it would approve.
func (g GitHub) reviews(ctx context.Context, repository string, number int32, rest string, answer any) error {
	return g.call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d/reviews%s", number, rest), nil, answer)
}

// pages reads a list to its end.
func pages[T any](read func(page string, answer *[]T) error) (all []T, err error) {
	for page := 1; page <= mostPages; page++ {
		var some []T
		if err := read(fmt.Sprintf("?per_page=50&limit=50&page=%d", page), &some); err != nil {
			return nil, err
		}
		if all = append(all, some...); len(some) < 50 {
			break
		}
	}
	return all, nil
}

// comment writes on a pull request, unless a bot or tada itself has written a
// comment with this mark already. A person who copies the mark changes nothing.
func (g GitHub) comment(ctx context.Context, repository string, pull Pull, mark, text string) error {
	comments, err := pages(func(page string, answer *[]apiRemark) error {
		return g.call(ctx, repository, http.MethodGet, fmt.Sprintf("/issues/%d/comments%s", pull.Number, page), nil, answer)
	})
	if err != nil {
		return err
	}
	if slices.ContainsFunc(comments, func(c apiRemark) bool { return g.byProgram(c.User, pull) && strings.HasPrefix(c.Body, mark) }) {
		return nil
	}
	return g.call(ctx, repository, http.MethodPost, fmt.Sprintf("/issues/%d/comments", pull.Number), map[string]any{"body": mark + "\n" + text}, nil)
}

// byProgram says that no person wrote something. At the stand-in, which does not
// mark bots, tada is who opened the pull request.
func (g GitHub) byProgram(who User, pull Pull) bool {
	return who.Type == "Bot" || strings.HasSuffix(who.Login, "[bot]") || g.standIn() && strings.EqualFold(who.Login, pull.User.Login)
}

// ciCheck is what one part of CI says about a commit.
type ciCheck struct {
	name          string
	ended, failed bool
	at            time.Time
	text          string // what it says itself
	run, job      int64  // the ids at GitHub; job only for GitHub Actions
}

// checks returns what CI says about a commit: the check runs of apps, such as
// GitHub Actions, and the older statuses.
func (g GitHub) checks(ctx context.Context, repository, commit string) (all []ciCheck, err error) {
	token, err := g.Tokens.Reader(ctx, repository)
	if err != nil {
		return nil, err
	}
	get := func(path string, answer any) error {
		return call(ctx, "token "+token, http.MethodGet, g.API+"/repos/"+repository+path, nil, answer)
	}
	var status struct {
		Statuses []struct {
			Context     string    `json:"context"`
			State       string    `json:"state"`
			Status      string    `json:"status"` // the state, at the stand-in
			Description string    `json:"description"`
			UpdatedAt   time.Time `json:"updated_at"`
		} `json:"statuses"`
	}
	if err := get("/commits/"+commit+"/status?per_page=100", &status); err != nil {
		return nil, err
	}
	for _, s := range status.Statuses {
		state := cmp.Or(s.State, s.Status)
		all = append(all, ciCheck{name: s.Context, ended: state != "pending", failed: state == "failure" || state == "error", at: s.UpdatedAt, text: s.Description})
	}
	if g.standIn() {
		return all, nil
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
		if err := get(fmt.Sprintf("/commits/%s/check-runs?per_page=100&page=%d", commit, page), &answer); err != nil {
			return nil, err
		}
		for _, r := range answer.Runs {
			// One that somebody cancelled, or that waits for a person, is no fault of the change.
			check := ciCheck{name: r.Name, ended: r.Status == "completed", failed: r.Conclusion == "failure" || r.Conclusion == "timed_out", at: r.CompletedAt, run: r.ID,
				text: strings.TrimSpace(r.Output.Title + "\n" + r.Output.Summary)}
			if r.App.Slug == "github-actions" { // where a check run is a job, with the same id
				check.job = r.ID
			}
			all = append(all, check)
		}
		if len(answer.Runs) < 100 {
			break
		}
	}
	return all, nil
}

// why adds to a failed check what GitHub knows about it: its annotations, the
// step that failed and the end of its log. Each of them can be missing.
func (g GitHub) why(ctx context.Context, repository string, check ciCheck) string {
	var b strings.Builder
	b.WriteString(shorten(check.text, 2000))
	token, err := g.Tokens.Reader(ctx, repository)
	if err != nil || check.run == 0 {
		return b.String()
	}
	get := func(path string, answer any) error {
		return call(ctx, "token "+token, http.MethodGet, g.API+"/repos/"+repository+path, nil, answer)
	}
	var notes []struct {
		Path    string `json:"path"`
		Line    int    `json:"start_line"`
		Level   string `json:"annotation_level"`
		Message string `json:"message"`
	}
	if err := get(fmt.Sprintf("/check-runs/%d/annotations?per_page=50", check.run), &notes); err == nil {
		written := 0
		for _, n := range notes {
			if n.Level == "failure" && written < 10 {
				fmt.Fprintf(&b, "\n%s:%d: %s", shorten(n.Path, 200), n.Line, shorten(n.Message, 500))
				written++
			}
		}
	}
	if check.job == 0 {
		return strings.TrimSpace(b.String())
	}
	var job struct {
		Steps []struct {
			Name       string `json:"name"`
			Conclusion string `json:"conclusion"`
		} `json:"steps"`
	}
	if err := get(fmt.Sprintf("/actions/jobs/%d", check.job), &job); err == nil {
		for _, step := range job.Steps {
			if step.Conclusion == "failure" {
				fmt.Fprintf(&b, "\nThe step that failed: %s", shorten(step.Name, 200))
			}
		}
	}
	if log, err := jobLog(ctx, token, fmt.Sprintf("%s/repos/%s/actions/jobs/%d/logs", g.API, repository, check.job)); err == nil && log != "" {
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
	resp, err := client.Do(req)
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
	if resp, err = client.Do(req); err != nil {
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

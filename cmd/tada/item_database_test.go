//go:build postgres

// The backlog commands against the handlers of api and a real Postgres, with
// sessions that the check of api looks up: `make backlog-test`.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/backlogimport"
	classes "tada/internal/failures"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/overview"
	"tada/internal/pipeline"
	"tada/internal/platformconfig/platformconfigtest"
	"tada/internal/promotion"
	"tada/internal/recordeddata"
	"tada/internal/repositories"
	"tada/internal/review"
	"tada/internal/runcontrol"
	scores "tada/internal/scoreboard"
)

type cli struct {
	*testing.T
	pool       *pgxpool.Pool
	fixtures   *pgxpool.Pool // the administrator, who prepares what no service may do
	repository string        // on staging
	product    string        // on GitHub
	tokens     map[string]string
}

func newCLI(t *testing.T) *cli {
	t.Helper()
	fixtures, err := pgxpool.New(t.Context(), os.Getenv("ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(fixtures.Close)
	pool, err := pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	id := uuid.New()
	c := &cli{T: t, pool: pool, fixtures: fixtures, repository: "acme/cli-" + id.String(), product: "Acme/CLI-" + id.String(), tokens: map[string]string{}}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := fixtures.Exec(t.Context(), sql, args...)
		require.NoError(t, err)
	}
	exec("INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $2, $3 || '-product')", id, c.repository, c.product)
	c.product += "-product"
	for _, role := range []string{"viewer", "operator", "approver", "admin"} {
		person, token := uuid.New(), uuid.NewString()
		exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'cli-test', $1::uuid::text, $2)", person, role)
		exec("INSERT INTO role_bindings (person_id, role) VALUES ($1, $2)", person, role)
		sum := sha256.Sum256([]byte(token))
		exec("INSERT INTO sessions (token_sha256, person_id) VALUES ($1, $2)", sum[:], person)
		c.tokens[role] = token
	}

	sessions := &auth.Sessions{Pool: pool, Issuer: "cli-test"}
	options := connect.WithInterceptors(sessions.Check())
	signed := platformconfigtest.Shipped(t)
	mux := http.NewServeMux()
	mux.Handle(tadav1connect.NewSessionServiceHandler(auth.SessionAPI{Sessions: sessions}, options))
	mux.Handle(tadav1connect.NewAssistantServiceHandler(auth.AssistantAPI{Sessions: sessions}, options))
	mux.Handle(tadav1connect.NewControlServiceHandler(runcontrol.API{Pool: pool}, options))
	mux.Handle(tadav1connect.NewChangeServiceHandler(review.ChangeAPI{ChangeServiceHandler: promotion.API{Pool: pool}, Pool: pool}, options))
	mux.Handle(tadav1connect.NewBacklogServiceHandler(backlog.API{Backlog: backlog.Backlog{Pool: pool, Service: "api"}}, options))
	mux.Handle(tadav1connect.NewReleaseServiceHandler(backlog.ReleaseAPI{API: backlog.API{Backlog: backlog.Backlog{Pool: pool, Service: "api"}}}, options))
	mux.Handle(tadav1connect.NewPlanServiceHandler(backlog.PlanAPI{API: backlog.API{Backlog: backlog.Backlog{Pool: pool, Service: "api"}}}, options))
	mux.Handle(tadav1connect.NewRunServiceHandler(pipeline.API{Pool: pool, Definitions: signed}, options))
	mux.Handle(tadav1connect.NewModelServiceHandler(pipeline.ModelAPI{Pool: pool, Definitions: signed}, options))
	mux.Handle(tadav1connect.NewRepositoryServiceHandler(repositories.API{Pool: pool, Hosts: []string{"github", "git.example"}}, options))
	mux.Handle(tadav1connect.NewOverviewServiceHandler(overview.API{Pool: pool}, options)) // no evidence of gates: that needs object storage
	mux.Handle(tadav1connect.NewTranscriptServiceHandler(recordeddata.API{Pool: pool}, options))
	mux.Handle(tadav1connect.NewFailureServiceHandler(classes.API{Pool: pool}, options))
	mux.Handle(tadav1connect.NewScoreboardServiceHandler(scores.API{Pool: pool}, options))
	mux.Handle(tadav1connect.NewBacklogFilesServiceHandler(backlogimport.API{Backlog: backlog.Backlog{Pool: pool, Service: "api"}}, options))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	_, err = auth.NewBrowser(sessions, server.URL) // so that api says where its pages are
	require.NoError(t, err)
	t.Setenv("TADA_API", server.URL)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("TADA_REPOSITORY", c.repository)
	return c
}

// as runs a command with the session of somebody with this role.
func (c *cli) as(role string, args ...string) (string, error) {
	c.Helper()
	require.NoError(c, saveSession(c.tokens[role]))
	var out bytes.Buffer
	before, errorsBefore := stdout, stderr
	stdout, stderr = terminal{&out}, terminal{&out}
	defer func() { stdout, stderr = before, errorsBefore }()
	err := run(c.Context(), args)
	return out.String(), err
}

func (c *cli) do(args ...string) string {
	c.Helper()
	out, err := c.as("operator", args...)
	require.NoError(c, err, "%s\n%s", strings.Join(args, " "), out)
	return out
}

// json runs a command that reads, and checks what every such answer has.
func (c *cli) json(kind string, args ...string) map[string]any {
	c.Helper()
	out, err := c.as("viewer", append(args, "--json")...)
	require.NoError(c, err)
	var answer map[string]any
	require.NoError(c, json.Unmarshal([]byte(out), &answer), out)
	require.EqualValues(c, schemaVersion, answer["schemaVersion"])
	require.Equal(c, kind, answer["kind"])
	return answer
}

var itemNumber = regexp.MustCompile(`^[A-Z][A-Z0-9]*-\d+`)

func (c *cli) create(args ...string) string {
	c.Helper()
	number := itemNumber.FindString(c.do(append([]string{"item", "create"}, args...)...))
	require.NotEmpty(c, number)
	return number
}

// TestRuleWrong: criterion 2 of TASK-21.14, without the pages.
func TestRuleWrong(t *testing.T) {
	c := newCLI(t)
	number := c.create("Birds", "-d", "Add a migration.")
	_, err := c.as("viewer", "item", "rule-wrong", number, "r")
	require.ErrorContains(t, err, "operator")
	c.assistantOf("operator", "claude")
	_, err = c.as("claude", "item", "rule-wrong", number, "r")
	require.ErrorContains(t, err, "an assistant may not")
	answer, text, failed := c.tool("claude", "preview_release", map[string]any{"numbers": []string{number}})
	require.False(t, failed, text)
	require.Equal(t, "R1", at(answer, "items", 0, "refusedWork", 0, "rule"))
	require.NotNil(t, at(answer, "cost", "runLimitMicroeuro"))

	out := c.do("item", "rule-wrong", strings.ToLower(number), "They fly south")
	require.Contains(t, out, `R1 found "Add a migration": tada did not take this task.`)
	require.Contains(t, c.do("item", "history", number), "They fly south")
	_, err = c.as("operator", "item", "rule-wrong", number, "again")
	require.ErrorContains(t, err, "no rule holds back")
}

func numbersOf(items any) (found []string) {
	for _, i := range items.([]any) {
		found = append(found, i.(map[string]any)["number"].(string))
	}
	return found
}

// TestEveryCommand: criteria 1 to 3 of TASK-29.2.
func TestEveryCommand(t *testing.T) {
	c := newCLI(t)
	out, err := c.as("admin", "item", "settings", "--prefix", "MR", "--dod-default", "Documented")
	require.NoError(t, err)
	require.Contains(t, out, "Documented")
	require.Equal(t, "m-0\n", c.do("milestone", "create", "Phase 1", "--due", "2027-01-31"))
	c.do("milestone", "edit", "m-0", "-d", "The first one")

	epic := c.create("Epic")
	first := c.create("--priority", "high", "Before", "--parent", epic) // flags before and after
	second := c.create("Totals\u202e are wrong", "-d", "Line 1\nLine 2", "--type", "bug", "-l", "ui,money", "-m", "Phase 1", "-p", strings.ToLower(epic),
		"--blocked-by", first, "--ac", "It adds up, always", "--ac", "It is fast", "--ref", "docs/a,b.md", "--due", "2026-12-31", "--rank", "2.5", "-a", "@claude", "--ask", "Which page?")
	draft := c.create("Later", "--draft", "--discovered-from", second)

	// View.
	d := c.json("item", "item", "view", strings.ToLower(second))
	item := d["item"].(map[string]any)
	require.Equal(t, []any{"Totals\u202e are wrong", "ready", "bug", "2026-12-31", 2.5, "m-0", epic, true, false},
		[]any{item["title"], item["state"], item["type"], item["dueDate"], item["rank"], item["milestone"], item["parent"], item["blocked"], item["ready"]})
	require.Equal(t, []any{first}, item["openBlockers"])
	require.Equal(t, []any{"docs/a,b.md"}, d["references"])
	require.Equal(t, "It adds up, always", d["acceptanceCriteria"].([]any)[0].(map[string]any)["text"])
	require.Equal(t, "Documented", d["definitionOfDone"].([]any)[0].(map[string]any)["text"])
	require.Contains(t, d, "finalSummary", "an empty field is there too")
	text := c.do("item", "view", second)
	for _, want := range []string{"Totals<U+202E> are wrong", "Waits for:     " + first, "  Line 1\n  Line 2", "[ ] 1. It adds up, always", "Which page?", "No answer yet", "led to           " + draft} {
		require.Contains(t, text, want)
	}

	// List, filter and search, in the order of the work.
	all := []string{first, second, epic, draft}
	list := c.json("item-list", "item", "list")
	require.Equal(t, []string{first, epic, draft, second}[0], numbersOf(list["items"])[0], "the high priority first")
	require.ElementsMatch(t, all, numbersOf(list["items"]))
	for _, f := range []struct {
		want []string
		args []string
	}{
		{[]string{second}, []string{"--type", "bug"}}, {[]string{first}, []string{"--priority", "high,low"}}, {[]string{second}, []string{"-l", "money", "-l", "ui"}},
		{[]string{second}, []string{"-m", "m-0"}}, {[]string{first, second}, []string{"-p", epic}}, {[]string{second}, []string{"-a", "@claude"}},
		{[]string{draft}, []string{"--state", "draft"}}, {[]string{second}, []string{"--blocked"}}, {[]string{first, epic}, []string{"--ready"}},
		{[]string{second}, []string{"--questions"}}, {[]string{first}, []string{"--limit", "1"}}, {[]string{second}, []string{"--search", "ADDS UP"}}, {nil, []string{"--for-person"}},
	} {
		require.ElementsMatch(t, f.want, numbersOf(c.json("item-list", append([]string{"item", "list"}, f.args...)...)["items"]), "%v", f.args)
	}
	require.Equal(t, []string{second}, numbersOf(c.json("item-list", "item", "search", "line 2")["items"]))
	require.Contains(t, c.do("item", "list", "--blocked"), "waits for "+first)

	// The steps.
	flow := c.json("item-flow", "item", "flow")
	steps := flow["steps"].([]any)
	require.Len(t, steps, 2)
	require.Equal(t, []string{second}, numbersOf(steps[1].(map[string]any)["items"]))
	require.Equal(t, []string{draft}, numbersOf(flow["stuck"]))
	require.Contains(t, c.do("item", "flow", "-m", "m-0"), "== Step 2")

	// Edit: add, remove, replace and clear, also several at once.
	require.Len(t, strings.Split(strings.TrimSpace(c.do("item", "edit", first, second, "--add-label", "both")), "\n"), 2)
	c.do("item", "edit", second, "--title", "Totals", "--remove-label", "ui", "--clear-ref", "--add-related", draft, "--plan", "1. Look", "--append-plan", "2. Fix",
		"--append-notes", "Seen", "--check-ac", "1", "--remove-ac", "2", "--ac", "New", "--add-changed-file", "a.go", "--decision", "ADR-0038", "--due", "")
	d = c.json("item", "item", "view", second)
	item = d["item"].(map[string]any)
	require.Equal(t, []any{"Totals", "", []any{"money", "both"}, "1. Look\n\n2. Fix", "Seen", []any{}, []any{"a.go"}},
		[]any{item["title"], item["dueDate"], item["labels"], d["plan"], d["notes"], d["references"], d["changedFiles"]})
	require.EqualValues(t, []any{1.0, 3.0}, []any{d["acceptanceCriteria"].([]any)[0].(map[string]any)["number"], d["acceptanceCriteria"].([]any)[1].(map[string]any)["number"]})
	_, err = c.as("operator", "item", "edit", second, "--version", "1", "--plan", "other")
	require.ErrorContains(t, err, "Read it again")

	// Ask, answer, comment.
	c.do("item", "ask", second, "Before tax?")
	c.do("item", "answer", second, "2", "Yes, before")
	c.do("item", "comment", second, "Agreed")
	text = c.do("item", "view", second)
	require.Contains(t, text, "Answer of operator")
	require.Contains(t, text, "Agreed")

	// Take, finish, and what that frees.
	require.Contains(t, c.do("item", "take", first), "taken by operator")
	_, err = c.as("admin", "item", "take", first)
	require.ErrorContains(t, err, "taken by operator")
	_, err = c.as("admin", "item", "take", first, "--take-over")
	require.NoError(t, err)
	_, err = c.as("operator", "item", "edit", first, "--state", "done")
	require.ErrorContains(t, err, "taken by admin")
	_, err = c.as("admin", "item", "edit", first, "--state", "done")
	require.ErrorContains(t, err, "criteria") // the definition of done
	_, err = c.as("admin", "item", "edit", first, "--check-dod", "1", "--final-summary", "Done.", "--state", "done")
	require.NoError(t, err)
	require.Contains(t, numbersOf(c.json("item-list", "item", "list", "--ready")["items"]), second)
	require.NotContains(t, c.do("item", "list"), first)
	require.Contains(t, c.do("item", "list", "--all"), first)

	// Drafts, archive, restore, delete.
	c.do("item", "promote", draft)
	c.do("item", "demote", draft)
	_, err = c.as("operator", "item", "restore", draft)
	require.ErrorContains(t, err, "is draft")
	c.do("item", "archive", draft, "Nobody needs it")
	require.Contains(t, c.do("item", "view", draft), "Nobody needs it")
	c.do("item", "restore", draft)
	require.Equal(t, "ready", c.json("item", "item", "view", draft)["item"].(map[string]any)["state"])
	_, err = c.as("admin", "item", "delete", draft)
	require.ErrorContains(t, err, "--yes")
	_, err = c.as("operator", "item", "delete", "--yes", draft)
	require.ErrorContains(t, err, "role admin")
	_, err = c.as("admin", "item", "delete", "--yes", draft)
	require.ErrorContains(t, err, "remove the links first")
	c.do("item", "edit", draft, "--clear-related", "--clear-discovered-from")
	_, err = c.as("admin", "item", "delete", "--yes", draft)
	require.NoError(t, err)

	// Requests.
	require.Contains(t, c.do("request", "raise", "May we use ghcr.io?", "--reason", "The linter is there", "--waiting", second), "request 1")
	require.Contains(t, c.do("item", "list", "--blocked"), "waits for request 1")
	require.Len(t, c.json("request-list", "request", "list", "--open")["requests"], 1)
	require.Contains(t, c.do("request", "list"), "needs an answer of an admin")
	c.do("item", "edit", second, "--stop-waiting-for", "1")

	// The rest of what reads.
	require.NotEmpty(t, c.json("item-history", "item", "history", second)["entries"])
	require.Contains(t, c.do("item", "history", second), `title: "Totals<U+202E> are wrong" -> "Totals"`)
	require.EqualValues(t, 1, c.json("milestone-list", "milestone", "list")["milestones"].([]any)[0].(map[string]any)["itemCount"])
	require.Contains(t, c.do("milestone", "list"), "Phase 1  (0 of 1 items are done")
	c.json("backlog-settings", "item", "settings")

	// A viewer reads only.
	_, err = c.as("viewer", "item", "comment", second, "x")
	require.ErrorContains(t, err, "role operator")

	// The repository of the checkout, by its name on GitHub.
	t.Setenv("TADA_REPOSITORY", "")
	require.Contains(t, c.do("item", "view", second, "--repo", c.product), "Totals")
	dir := t.TempDir()
	t.Chdir(dir)
	_, err = c.as("operator", "item", "list")
	require.ErrorContains(t, err, "which repository?")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git", "objects"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git", "refs"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[remote \"origin\"]\n\turl = git@github.com:"+c.product+".git\n"), 0o600))
	require.Contains(t, c.do("item", "list"), second)
}

// TestInstructionsWork runs every command that the instructions show, in their
// order. So they cannot name a command or a flag that does not exist.
func TestInstructionsWork(t *testing.T) {
	c := newCLI(t)
	_, err := c.as("admin", "item", "settings", "--prefix", "MR")
	require.NoError(t, err)
	for i := 1; i <= 15; i++ {
		require.Equal(t, fmt.Sprintf("MR-%d", i), c.create(fmt.Sprintf("Item %d", i), "--ac", "One", "--ac", "Two"))
	}
	count := 0
	for _, line := range shownCommands() {
		// The version is one that the reader has read.
		if slices.Contains(line, "--version") {
			line[slices.Index(line, "--version")+1] = fmt.Sprint(c.json("item", "item", "view", "MR-12")["item"].(map[string]any)["version"])
		}
		c.do(line...)
		count++
	}
	require.Greater(t, count, 15)
	view := c.do("item", "view", "MR-12")
	require.Contains(t, view, "State:         done")
	require.Contains(t, view, "The discount counts once.")
}

// TestOldCommands: criterion 6 of TASK-29.2: item, start and run as before.
func TestOldCommands(t *testing.T) {
	c := newCLI(t)
	file := filepath.Join(t.TempDir(), "bug.md")
	require.NoError(t, os.WriteFile(file, []byte("# Totals are wrong\n\nThey are too high.\n"), 0o600))
	id := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f-]{27}`)

	out := c.do("item", "--source", "https://example.com/1", c.repository, file)
	require.Regexp(t, `^work item [0-9a-f-]{36}\nto start a run on it: tada start [0-9a-f-]{36}\n$`, out)
	item := id.FindString(out)
	var number, state, kind, title, body, source string
	require.NoError(t, c.pool.QueryRow(t.Context(), "SELECT number, state, type, title, body, source_url FROM work_items WHERE id = $1", item).Scan(&number, &state, &kind, &title, &body, &source))
	require.Equal(t, []string{"draft", "bug", "Totals are wrong", "They are too high.", "https://example.com/1"}, []string{state, kind, title, body, source})

	require.Contains(t, c.do("start", "--pipeline", "bugfix", "--detach", "--model", "claude-sonnet-5-5", "--mode", "fake", "--script", "s", item), "to follow it: tada follow ")
	require.Contains(t, c.do("item", "view", number), "State:         in progress")
	require.Contains(t, c.do("run", "--pipeline", "bugfix", "--detach", "--model", "claude-sonnet-5-5", "--mode", "fake", "--script", "s", c.repository, file), "to follow it: tada follow ")

	_, err := c.as("operator", "item", c.repository)
	require.ErrorContains(t, err, "usage: tada item")
	_, err = c.as("operator", "item", "veiw", "MR-1")
	require.ErrorContains(t, err, "nor a command for items")
}

// TestStartByNumber: TASK-64. The number needs a repository, the long id none,
// and the person reads which item it is.
func TestStartByNumber(t *testing.T) {
	c := newCLI(t)
	_, err := c.as("admin", "item", "settings", "--prefix", "MR")
	require.NoError(t, err)
	start := func(args ...string) (string, error) {
		return c.as("operator", append([]string{"start", "--pipeline", "bugfix", "--detach", "--model", "claude-sonnet-5-5", "--mode", "fake", "--script", "s"}, args...)...)
	}
	runs := func() (n int) {
		t.Helper()
		require.NoError(t, c.pool.QueryRow(t.Context(), "SELECT count(*) FROM runs r JOIN work_items w ON w.id = r.work_item_id JOIN repositories p ON p.id = w.repository_id WHERE p.staging_name = $1", c.repository).Scan(&n))
		return n
	}
	started := func(number, title string, args ...string) {
		t.Helper()
		before := runs()
		out, err := start(args...)
		require.NoError(t, err, out)
		require.Regexp(t, "(?m)^"+regexp.QuoteMeta(number+" in "+c.repository+": "+title)+"\nrun [0-9a-f-]{36}$", out)
		require.Equal(t, before+1, runs())
		require.Contains(t, c.do("item", "view", "--repo", c.repository, number), "State:         in progress")
	}
	refused := func(want string, args ...string) {
		t.Helper()
		before := runs()
		_, err := start(args...)
		require.ErrorContains(t, err, want)
		require.ErrorContains(t, err, "Nothing was started")
		require.Equal(t, before, runs())
	}
	var numbers []string
	for _, title := range []string{"One", "Two", "Three", "Four"} {
		numbers = append(numbers, c.create(title, "--description", "x"))
	}
	last := c.json("item", "item", "view", numbers[3])["item"].(map[string]any)["id"].(string)

	started(numbers[0], "One", numbers[0])
	refused("tada item list", "MR-99")

	// --repo counts before TADA_REPOSITORY, and that before the checkout.
	checkout := t.TempDir()
	t.Chdir(checkout)
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git("init", "--quiet")
	git("remote", "add", "origin", "https://github.com/acme/another.git")
	t.Setenv("TADA_REPOSITORY", "acme/wrong")
	refused("acme/wrong", numbers[1])
	started(numbers[1], "Two", "--repo", c.repository, strings.ToLower(numbers[1]))
	t.Setenv("TADA_REPOSITORY", "")
	refused("acme/another", numbers[2])
	git("remote", "set-url", "origin", "https://github.com/"+c.repository+".git")
	started(numbers[2], "Three", numbers[2])

	git("remote", "remove", "origin")
	refused("--repo <owner/name>", numbers[3])
	started(numbers[3], "Four", last)
}

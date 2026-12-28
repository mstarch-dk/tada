//go:build postgres

// Secrets that a person or their assistant writes, against the handlers of api
// and a real Postgres: `make backlog-test RUN=TestTypedSecret`.
package main

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// types lets a person sit at the terminal and type this. Empty: there is none.
func types(t *testing.T, answer string) {
	t.Helper()
	before := question
	t.Cleanup(func() { question = before })
	question = func() io.Reader {
		if answer == "" {
			return nil
		}
		return strings.NewReader(answer)
	}
}

// inDatabase names the tables that have a text anywhere.
func (c *cli) inDatabase(text string) (found []string) {
	c.Helper()
	rows, err := c.fixtures.Query(c.Context(), "SELECT tablename::text FROM pg_tables WHERE schemaname = 'public'")
	require.NoError(c, err)
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(c, err)
	for _, table := range tables {
		var there bool
		require.NoError(c, c.fixtures.QueryRow(c.Context(), "SELECT EXISTS (SELECT 1 FROM "+pgx.Identifier{table}.Sanitize()+" t WHERE position($1 in t::text) > 0)", text).Scan(&there))
		if there {
			found = append(found, table)
		}
	}
	return found
}

// secretOf is new for each use, so that what other tests stored does not count.
// It is put together, so that nobody who scans this repository finds a secret.
func secretOf() (id, secret string) {
	id = strings.ReplaceAll(uuid.NewString(), "-", "")
	return id, "ghp_" + id
}

var codeOf = regexp.MustCompile(confirmEnv + `=([0-9a-f]{64})`)

func logged(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	before := log.Writer()
	t.Cleanup(func() { log.SetOutput(before) })
	log.SetOutput(&logs)
	return &logs
}

func TestTypedSecretCommandLine(t *testing.T) {
	c := newCLI(t)
	logs := logged(t)
	id, secret := secretOf()

	// A script gets the code for exactly this text.
	types(t, "")
	command := []string{"item", "create", "The key", "-d", "It is " + secret}
	out, err := c.as("operator", command...)
	require.ErrorContains(t, err, "description (a GitHub or GitLab token). Nothing was stored")
	require.NotContains(t, out+err.Error(), id)
	require.Empty(t, c.inDatabase(id))
	code := codeOf.FindStringSubmatch(err.Error())
	require.NotNil(t, code, err)

	t.Setenv(confirmEnv, code[1])
	_, err = c.as("operator", "item", "create", "The key", "-d", "Now it is "+secret)
	require.ErrorContains(t, err, "Nothing was stored", "the code is for another text")
	_, err = c.as("admin", command...)
	require.ErrorContains(t, err, "Nothing was stored", "the code is of another person")
	require.Empty(t, c.inDatabase(id))
	number := c.create(command[2:]...)
	require.Contains(t, c.do("item", "view", number), id)
	t.Setenv(confirmEnv, "")

	// At a terminal, tada asks.
	id, secret = secretOf()
	types(t, "no\n")
	out, err = c.as("operator", "item", "edit", number, "--comment", secret)
	require.ErrorContains(t, err, "nothing was stored")
	require.Contains(t, out, "comments, entry 1: a GitHub or GitLab token")
	require.NotContains(t, out+err.Error(), id)
	require.Empty(t, c.inDatabase(id))

	// Several items at once: all, or none.
	other := c.create("Another")
	_, err = c.as("operator", "item", "edit", number, other, "--add-label", secret)
	require.Error(t, err)
	require.Empty(t, c.inDatabase(id))
	types(t, "yes\n")
	c.do("item", "edit", number, other, "--add-label", secret)
	for _, n := range []string{number, other} {
		require.Contains(t, c.do("item", "view", n), id)
	}
	// Nobody has to confirm what they take out, and an error does not repeat it.
	types(t, "")
	c.do("item", "edit", number, "--remove-label", secret)
	out, err = c.as("operator", "item", "edit", number, "--remove-label", secret)
	require.ErrorContains(t, err, "[secret removed]")
	require.NotContains(t, out+err.Error(), id)
	require.NotContains(t, logs.String(), id)
}

// TestTypedSecretPlaces: the other ways in which a text of a person reaches an
// agent, with the client of the pages. The check comes before the handler, so no
// run is needed.
func TestTypedSecretPlaces(t *testing.T) {
	c := newCLI(t)
	logs := logged(t)
	id, secret := secretOf()
	session := connect.WithInterceptors(withSession(c.tokens["admin"]))
	runs := tadav1connect.NewRunServiceClient(http.DefaultClient, apiURL(), session)
	items := tadav1connect.NewBacklogServiceClient(http.DefaultClient, apiURL(), session)
	run := uuid.NewString()
	for name, call := range map[string]func() error{
		"answer to an agent": func() error {
			_, err := runs.AnswerRun(t.Context(), connect.NewRequest(&tadav1.AnswerRunRequest{RunId: run, Answers: map[int32]string{1: secret}}))
			return err
		},
		"message": func() error {
			_, err := runs.SendMessage(t.Context(), connect.NewRequest(&tadav1.SendMessageRequest{RunId: run, Text: secret}))
			return err
		},
		"work item": func() error {
			_, err := runs.CreateWorkItem(t.Context(), connect.NewRequest(&tadav1.CreateWorkItemRequest{Repository: c.repository, Title: "x", Body: secret}))
			return err
		},
		"start": func() error {
			_, err := runs.StartRun(t.Context(), connect.NewRequest(&tadav1.StartRunRequest{WorkItemId: run, Request: secret}))
			return err
		},
		"request": func() error {
			_, err := items.RaiseRequest(t.Context(), connect.NewRequest(&tadav1.RaiseRequestRequest{Repository: c.repository, Question: "May I?", Reason: secret}))
			return err
		},
		"milestone": func() error {
			_, err := items.CreateMilestone(t.Context(), connect.NewRequest(&tadav1.CreateMilestoneRequest{Repository: c.repository, Change: &tadav1.MilestoneChange{Title: new("m"), Description: &secret}}))
			return err
		},
		"defaults": func() error {
			_, err := items.ChangeBacklogSettings(t.Context(), connect.NewRequest(&tadav1.ChangeBacklogSettingsRequest{Repository: c.repository, Settings: &tadav1.BacklogSettings{Prefix: "X", DoneDefaults: []string{secret}}}))
			return err
		},
	} {
		err := call()
		require.ErrorContains(t, err, "Nothing was stored", name)
		require.NotContains(t, err.Error(), id, name)
		about := typedSecrets(err)
		require.NotNil(t, about, name)
		require.Len(t, about.Confirmation, 64, name)
	}
	require.Empty(t, c.inDatabase(id))
	require.NotContains(t, logs.String(), id)
}

func TestTypedSecretAssistant(t *testing.T) {
	c := newCLI(t)
	logs := logged(t)
	id, secret := secretOf()
	number := c.create("The key")
	c.assistantOf("operator", "claude")
	types(t, "yes\n") // also at a terminal of its own, it is not asked

	for name, arguments := range map[string]m{
		"create_item": {"title": "x", "description": secret}, "add_note": {"number": number, "comment": secret},
		"raise_request": {"question": "May I use " + secret, "reason": "x"},
	} {
		_, text, failed := c.tool("claude", name, arguments)
		require.True(t, failed, name)
		require.Contains(t, text, "An assistant cannot confirm it", name)
		require.Contains(t, text, "your person writes the text on the pages of tada", name)
		require.NotContains(t, text, id, name)
		require.NotContains(t, text, confirmEnv, name)
	}

	// Its person's code does not help it, on the command line or in the header.
	types(t, "")
	command := []string{"item", "create", "x", "-d", secret}
	_, err := c.as("operator", command...)
	code := codeOf.FindStringSubmatch(err.Error())
	require.NotNil(t, code)
	t.Setenv(confirmEnv, code[1])
	out, err := c.as("claude", command...)
	require.ErrorContains(t, err, "An assistant cannot confirm it")
	require.NotContains(t, out+err.Error(), confirmEnv)
	_, _, failed := c.tool("claude", "create_item", m{"title": "x", "description": secret})
	require.True(t, failed)
	require.Empty(t, c.inDatabase(id))
	require.NotContains(t, logs.String(), id)
}

func TestTypedSecretImport(t *testing.T) {
	if _, err := exec.LookPath("backlog"); err != nil {
		t.Skip("Backlog.md is not installed")
	}
	c := newCLI(t)
	logs := logged(t)
	id, secret := secretOf()
	project := t.TempDir()
	require.NoError(t, os.CopyFS(project, os.DirFS("../../internal/backlogimport/testdata/project")))
	add := exec.CommandContext(t.Context(), "backlog", "task", "create", "With a key", "-d", "It is "+secret)
	add.Dir = project
	said, err := add.CombinedOutput()
	require.NoError(t, err, string(said))

	types(t, "")
	out, err := c.as("admin", "backlog", "import", "--trial", project)
	require.Error(t, err)
	require.Regexp(t, `FIX-\d+, description \(a GitHub or GitLab token\)`, out)
	require.NotContains(t, out, id)
	command := []string{"backlog", "import", "--accept-losses", "11", project}
	out, err = c.as("admin", command...)
	require.ErrorContains(t, err, "Nothing was stored")
	require.NotContains(t, out+err.Error(), id)
	require.Empty(t, c.inDatabase(id))
	require.Empty(t, c.json("item-list", "item", "list")["items"], "all or nothing")

	t.Setenv(confirmEnv, codeOf.FindStringSubmatch(err.Error())[1])
	out, err = c.as("admin", command...)
	require.NoError(t, err)
	require.Contains(t, out, "Imported 7 items")
	t.Setenv(confirmEnv, "")
	out, err = c.as("admin", command...)
	require.NoError(t, err, "nothing is stored, so nobody is asked")
	require.Contains(t, out, "Nothing was changed.")
	require.NotContains(t, logs.String(), id)
}

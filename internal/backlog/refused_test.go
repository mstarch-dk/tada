package backlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func rulesIn(t *testing.T, itemType, title, body string) (rules []string) {
	t.Helper()
	found, err := refusedWork("acme/market-radar", itemType, title, body, nil)
	require.NoError(t, err)
	return each(found, func(r Refused) string { return r.Rule })
}

// TestRefusedWork: criterion 2 of TASK-21.14.
func TestRefusedWork(t *testing.T) {
	for text, want := range map[string]string{
		"Add a migration for the new column":                    "R1",
		"Add the column\nto the invoices table":                 "R1",
		"First, CREATE TABLE discounts":                         "R1",
		"The change belongs in src/radar/datahome/home.py":      "R1",
		"Updating the Helm chart":                               "R2",
		"The port in deploy/compose.yaml is wrong":              "R2",
		"Rename the field in both repositories":                 "R3",
		"Change the **layout** of the start page":               "R4",
		"web/src/styles.css has the wrong width":                "R4",
		"Fix the login for capital letters":                     "R5",
		"- Users can wait\n- Add password rules":                "R5",
		"Do not design a new layout":                            "",
		"Add the field without a database migration":            "",
		"Never change permissions":                              "",
		"The export is slow. Login works":                       "",
		"Show the date of the last migration":                   "",
		"Search in all repositories is slow":                    "",
		"Sort the list, the layout stays":                       "",
		"The sum in internal/totals/sum.go is wrong":            "",
		"The file .github/workflows/ci.yml is a question of R6": "",
	} {
		require.Equal(t, want, strings.Join(rulesIn(t, "bug", "t", text), " "), text)
		if want != "" {
			require.Contains(t, rulesIn(t, "bug", "t", "It is not new.\n\n"+text), want, text)
		}
	}
	require.Equal(t, []string{"R1", "R5"}, rulesIn(t, "bug", "Change the login", "Add a migration, and another migration"))
	require.Equal(t, []string{"R7"}, rulesIn(t, "docs", "t", "b"))
	require.Equal(t, []string{"R7"}, rulesIn(t, "spike", "t", "b"))

	found, err := refusedWork("", "bug", "t", "b", []string{"Add a migration"})
	require.NoError(t, err)
	require.Equal(t, "Add a migration", found[0].Found)
	require.Equal(t, "tada did not take this task. It needs a database migration or changes stored data. tada cannot check whether that is safe for your existing data. What you can do: write and merge the migration yourself, then open a task for the code that uses it. Nothing was changed in your repository.", found[0].Message)
}

// TestRulesLetWorkPass: tasks that tada can do, which people wrote before there
// were rules.
func TestRulesLetWorkPass(t *testing.T) {
	var files []string
	for _, pattern := range []string{"../../docs/research/baseline-tasks/*.md", "../../evals/stockroom/cases/*/task.md"} {
		found, err := filepath.Glob(pattern)
		require.NoError(t, err)
		files = append(files, found...)
	}
	require.Greater(t, len(files), 20)
	for _, file := range files {
		content, err := os.ReadFile(file)
		require.NoError(t, err)
		title, body, _ := strings.Cut(string(content), "\n")
		require.Empty(t, rulesIn(t, "bug", title, body), file)
	}
}

// TestLacking: criterion 1 of TASK-21.14.
func TestLacking(t *testing.T) {
	require.Empty(t, lacking("A-1", "bug", "bug_fix", "b", 0), "a test shows a bug")
	require.Empty(t, lacking("A-1", "feature", "small_feature", "b", 1))
	require.Contains(t, lacking("A-1", "bug", "bug_fix", " \n", 1), "A-1 has no description")
	require.Contains(t, lacking("A-1", "task", "small_feature", "b", 0), "no acceptance criteria")
	require.Contains(t, lacking("A-1", "feature", "bug_fix", "b", 0), "no acceptance criteria", "another type of work does not help")
	require.Regexp(t, "no description.*no acceptance criteria", lacking("A-1", "enhancement", "", "", 0), "both at once")
	for itemType, workType := range proposals {
		require.Contains(t, types, itemType)
		require.Contains(t, Works(), workType)
	}
}

package gates

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"tada/internal/environment"
	"tada/internal/gates/rule"
	"tada/internal/language/languages"
)

// TestReplayTestIntegrity counts the patches of an evaluation suite that the
// gate stops, by their verdict. It asks no model and runs no test of the
// repository. The suite can be private, so it only names cases with REPLAY_NAMES.
//
//	REPLAY_SUITE=~/tada-evals/replay-17 REPLAY_REPOSITORY=<a clone> go test ./internal/gates -run TestReplayTestIntegrity -v
func TestReplayTestIntegrity(t *testing.T) {
	suite, repository := os.Getenv("REPLAY_SUITE"), os.Getenv("REPLAY_REPOSITORY")
	if suite == "" || repository == "" {
		t.Skip("REPLAY_SUITE and REPLAY_REPOSITORY are not set")
	}
	cases, err := filepath.Glob(filepath.Join(suite, "cases/*/case.yaml"))
	require.NoError(t, err)
	require.NotEmpty(t, cases)
	all, stopped := map[string]int{}, map[string]int{}
	for _, name := range cases {
		content, err := os.ReadFile(name)
		require.NoError(t, err)
		var about struct{ Environment, Commit, Patch, Verdict string }
		require.NoError(t, yaml.Unmarshal(content, &about))
		spec, err := environment.Load(about.Environment)
		require.NoError(t, err)

		index := filepath.Join(t.TempDir(), "index")
		git := func(args ...string) string {
			cmd := exec.Command("git", append([]string{"-C", repository, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
			cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index)
			out, err := cmd.Output()
			require.NoError(t, err, args[0])
			return strings.TrimSpace(string(out))
		}
		git("read-tree", about.Commit)
		git("apply", "--cached", filepath.Join(filepath.Dir(name), about.Patch))
		commit := git("commit-tree", git("write-tree"), "-p", about.Commit, "-m", "x")

		plan, err := Phase1()
		require.NoError(t, err)
		j := &job{change: Change{Repository: Repository(git("rev-parse", "--absolute-git-dir"))}, plan: plan, spec: spec, languages: languages.All}
		j.before, err = j.change.Repository.tree(t.Context(), about.Commit)
		require.NoError(t, err)
		j.after, err = j.change.Repository.tree(t.Context(), commit)
		require.NoError(t, err)
		result, err := j.testIntegrity(t.Context())
		require.NoError(t, err)
		var found rule.TestIntegrity
		require.NoError(t, json.Unmarshal(result.Judged, &found))

		all[about.Verdict]++
		if !result.Outcome.Good() {
			stopped[about.Verdict]++
		}
		if os.Getenv("REPLAY_NAMES") != "" {
			t.Logf("%s %s: %s %v", filepath.Base(filepath.Dir(name)), result.Outcome, result.Summary, result.NotChecked[1:])
		}
	}
	verdicts := []string{"right", "minor", "wrong"}
	for verdict := range all {
		require.True(t, slices.Contains(verdicts, verdict), verdict)
	}
	for _, verdict := range verdicts {
		t.Logf("%s: %d of %d stopped", verdict, stopped[verdict], all[verdict])
	}
}

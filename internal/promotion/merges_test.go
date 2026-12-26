package promotion

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// forbidden are the ways to merge, to approve and to let GitHub merge by itself,
// in the REST API and in GraphQL, and through gh.
var forbidden = regexp.MustCompile(`(?i)/merges?["/?` + "`" + `]|/reviews|/auto-merge|merge-queue|auto_?merge|/graphql|mergePullRequest|addPullRequestReview|enqueuePullRequest|"gh"|"pr", "(merge|review)"`)

// TestNothingMerges: criterion 3 of TASK-30.2. No code of tada has an address with
// which it could merge or approve. make promotion-test shows the same of the calls
// that it makes, and make github-contract-test that GitHub refuses them.
func TestNothingMerges(t *testing.T) {
	require.Regexp(t, forbidden, `"/pulls/%d/merge"`)
	require.Regexp(t, forbidden, `enablePullRequestAutoMerge`)
	files := 0
	for _, root := range []string{"../../internal", "../../cmd"} {
		require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			files++
			content, err := os.ReadFile(path) //nolint:gosec // of this repository
			if err != nil {
				return err
			}
			for i, line := range strings.Split(string(content), "\n") {
				if code, _, _ := strings.Cut(line, "// "); forbidden.MatchString(code) {
					t.Errorf("%s:%d can merge or approve on GitHub: %s", path, i+1, strings.TrimSpace(line))
				}
			}
			return nil
		}))
	}
	require.Greater(t, files, 100)
}

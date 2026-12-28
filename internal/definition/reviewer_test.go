package definition

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"tada/definitions"
)

// withReviewer are the shipped definitions, with the shipped reviewer in the
// pipeline and a model for the implementer.
func withReviewer(t *testing.T, implementer, reviewer string) error {
	t.Helper()
	files := fstest.MapFS{}
	require.NoError(t, fs.WalkDir(definitions.Files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(definitions.Files, name)
		files[name] = &fstest.MapFile{Data: content}
		return err
	}))
	change := func(name, old, with string) {
		before := string(files[name].Data)
		require.Equal(t, 1, strings.Count(before, old), "%s: %s", name, old)
		files[name] = &fstest.MapFile{Data: []byte(strings.Replace(before, old, with, 1))}
	}
	if implementer != "" {
		change("agents/implementer.yaml", "{chosen_at_start: true}", "{primary: "+implementer+"}")
	}
	if reviewer != "" {
		change("agents/reviewer.yaml", "{primary: claude-sonnet-5-5}", "{primary: "+reviewer+"}")
	}
	change("pipelines/bugfix.yaml", "  - id: approve\n", "  - {id: review, kind: agent, agent: reviewer}\n  - id: approve\n")
	_, err := Load(files, Known)
	return err
}

// TestShippedReviewer: the reviewer that is shipped is refused in a pipeline
// whose implementer uses a model of its family.
func TestShippedReviewer(t *testing.T) {
	require.NoError(t, withReviewer(t, "mistral-5-flash", ""))
	require.NoError(t, withReviewer(t, "zai-org/GLM-5.3", ""))
	require.ErrorContains(t, withReviewer(t, "claude-sonnet-5-5", ""), "claude-sonnet-5-5 and claude-sonnet-5-5 are both of the family claude")
	require.ErrorContains(t, withReviewer(t, "mistral-5-flash", "mistral-5-flash"), "both of the family mistral")
	require.NoError(t, withReviewer(t, "", ""), "the model of the implementer is not known yet, so Independent decides at the start")
}

// TestTiersOfPipeline: both pipelines for changes have the same rules, and a second
// review needs a reviewer.
func TestTiersOfPipeline(t *testing.T) {
	set, err := Load(definitions.Files, Known)
	require.NoError(t, err)
	fix, work := set.Pipelines["bugfix"].Tiers, set.Pipelines["work"].Tiers
	require.NotEmpty(t, fix.Rules)
	require.Equal(t, work.Rules, fix.Rules)
	require.Empty(t, fix.AnotherReview)
	require.Equal(t, []Tier{HighTier}, work.AnotherReview)

	files := good(t)
	files["pipelines/bugfix.yaml"].Data = []byte(strings.NewReplacer(
		"      - id: review\n        kind: agent\n        agent: reviewer\n      - id: verdict\n        kind: gate\n        stages: [[review]]\n", "",
		"gate-results, review-findings", "gate-results").Replace(string(files["pipelines/bugfix.yaml"].Data)))
	_, err = Load(files, forTests)
	require.ErrorContains(t, err, "tier: the pipeline has no reviewer, so there can be no second review")
}

func TestIndependent(t *testing.T) {
	implementer := Agent{Role: "implementer"}
	reviewer := Agent{Role: "reviewer", Independence: Independence{OtherModelFamilyThan: []string{"implementer"}}}
	for name, c := range map[string]struct {
		agents    []Agent
		one, want string
	}{
		"another family":            {[]Agent{implementer, reviewer}, "mistral-5-flash", ""},
		"the same model":            {[]Agent{implementer, reviewer}, "claude-sonnet-5-5", "both of the family claude"},
		"the reviewer comes first":  {[]Agent{reviewer, implementer}, "claude-sonnet-5-5", "the role reviewer must use another model family than the role implementer"},
		"an unknown model":          {[]Agent{implementer, reviewer}, "new", "is not known"},
		"nobody has to be another":  {[]Agent{implementer, implementer}, "claude-sonnet-5-5", ""},
		"no implementer to compare": {[]Agent{reviewer, reviewer}, "", ""},
	} {
		err := Known.Independent(c.agents, map[string]string{"implementer": c.one, "reviewer": "claude-sonnet-5-5"})
		if c.want == "" {
			require.NoError(t, err, name)
		} else {
			require.ErrorContains(t, err, c.want, name)
		}
	}
	require.Error(t, Known.Independent([]Agent{implementer, reviewer}, map[string]string{"implementer": "mistral-5-flash"}), "a reviewer without a model")
}

package gates

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/gates/packages"
	"tada/internal/gates/rule"
)

// registry knows some packages, by system, name and version.
type registry map[string]packages.Info

func (r registry) Find(_ context.Context, p packages.Package) (packages.Info, error) {
	if p.Name == "outage" {
		return packages.Info{}, errors.New("no answer")
	}
	return r[p.System+" "+p.Name+" "+p.Version], nil
}

// TestDependencies has a seeded example for each reason, in each system.
func TestDependencies(t *testing.T) {
	day := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	known := func(licence string, advisories ...string) packages.Info {
		return packages.Info{Known: true, Published: day, Licences: []string{licence}, Advisories: advisories}
	}
	all := registry{
		"go github.com/google/uuid v1.6.0": known("BSD-3-Clause"),
		"go example.com/holes v1.0.0":      known("MIT", "GO-1"),
		"go example.com/holes v1.1.0":      known("MIT", "GO-1"),
		"go example.com/holes v1.2.0":      known("MIT", "GO-1", "GO-2"),
		"go example.com/holes v1.3.0":      known("MIT"),
		"go example.com/copyleft v1.0.0":   known("AGPL-3.0-only"),
		"go example.com/copyleft v1.1.0":   known("AGPL-3.0-only"),
		"go example.com/copyleft v1.2.0":   known("BUSL-1.1"),
		"npm holes 1.0.0":                  known("MIT", "GHSA-1"),
		"npm copyleft 1.0.0":               known("GPL-3.0-only"),
		"npm good 1.0.0":                   known("GPL-3.0-only OR MIT"),
		"pypi holes 1.0":                   known("MIT", "PYSEC-1"),
		"pypi copyleft 1.0":                known("non-standard"),
		"pypi good 1.0":                    known("MPL-2.0"),
	}
	base := map[string]string{
		"main.go": "package main\n", "package.json": "{}", "requirements.txt": "# none\n",
		"go.mod": "module x\n\nrequire (\n\texample.com/holes v1.0.0\n\texample.com/copyleft v1.0.0\n)\n",
	}
	mod := func(from, to string) map[string]string {
		return map[string]string{"go.mod": strings.Replace(base["go.mod"], from, to, 1)}
	}
	npm := func(line string) map[string]string {
		return map[string]string{"package.json": `{"dependencies": {` + line + `}}`}
	}
	for name, test := range map[string]struct {
		change map[string]string
		says   string
		fails  bool
	}{
		"no package":             {change: map[string]string{"main.go": "package main // x\n"}, says: "No new or changed packages."},
		"go":                     {change: mod("(\n", "(\n\tgithub.com/google/uuid v1.6.0\n"), says: "go github.com/google/uuid v1.6.0 (new, BSD-3-Clause)"},
		"go made-up name":        {change: mod("(\n", "(\n\tgithub.com/google/uuid v1.6.0\n\texample.com/holes/v2 v2.0.0\n"), says: "does not have these packages", fails: true},
		"update without holes":   {change: mod("holes v1.0.0", "holes v1.3.0"), says: "(before v1.0.0, MIT)"},
		"update with old holes":  {change: mod("holes v1.0.0", "holes v1.1.0"), says: "(before v1.0.0, MIT)"},
		"update with a new hole": {change: mod("holes v1.0.0", "holes v1.2.0"), says: "go example.com/holes v1.2.0 (GO-2)", fails: true},
		"same licence as main":   {change: mod("copyleft v1.0.0", "copyleft v1.1.0"), says: "AGPL-3.0-only"},
		"another licence":        {change: mod("copyleft v1.0.0", "copyleft v1.2.0"), says: "go example.com/copyleft v1.2.0 (BUSL-1.1)", fails: true},
		"npm":                    {change: npm(`"good": "1.0.0"`), says: "npm good 1.0.0 (new, GPL-3.0-only OR MIT)"},
		"npm vulnerability":      {change: npm(`"holes": "1.0.0"`), says: "known vulnerabilities that main does not have. Take a version without them, or do without the package: npm holes 1.0.0 (GHSA-1)", fails: true},
		"npm licence":            {change: npm(`"copyleft": "1.0.0"`), says: "npm copyleft 1.0.0 (GPL-3.0-only)", fails: true},
		"npm made-up name":       {change: npm(`"does-not-exist": "1.0.0"`), says: "npm does-not-exist 1.0.0 (unknown)", fails: true},
		"npm from git":           {change: npm(`"good": "git+https://evil.example/good"`), says: "do not come from the public registry", fails: true},
		"npm range":              {change: npm(`"good": "^1.0.0"`), says: "does not fix a version", fails: true},
		"python":                 {change: map[string]string{"requirements.txt": "good==1.0\n"}, says: "pypi good 1.0 (new, MPL-2.0)"},
		"python vulnerability":   {change: map[string]string{"requirements.txt": "holes==1.0\n"}, says: "pypi holes 1.0 (PYSEC-1)", fails: true},
		"python licence":         {change: map[string]string{"requirements.txt": "copyleft==1.0\n"}, says: "pypi copyleft 1.0 (unknown)", fails: true},
		"another language":       {change: map[string]string{"Cargo.lock": "x"}, says: "cannot read the packages in these changed files: Cargo.lock", fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			j := w.job(w.tree(w.commit(base)), w.tree(w.commit(test.change)))
			j.packages = all
			result, err := j.dependencies(t.Context())
			require.NoError(t, err)
			require.Equal(t, test.fails, result.Outcome == Failed, result.Summary)
			require.False(t, result.Stop, "the agent can take another package")
			require.Contains(t, result.Summary, test.says)
		})
	}

	// Nobody could look it up: that is no failure of the change, and no success.
	w := newWorld(t)
	j := w.job(w.tree(w.commit(base)), w.tree(w.commit(npm(`"outage": "1.0.0"`))))
	j.packages = all
	_, err := j.dependencies(t.Context())
	require.ErrorContains(t, err, "no answer")
	j.packages = nil
	_, err = j.dependencies(t.Context())
	require.ErrorContains(t, err, "nothing here knows packages")

	// The approver gets all of it.
	j = w.job(w.tree(w.commit(base)), w.tree(w.commit(mod("holes v1.0.0", "holes v1.1.0"))))
	j.packages = all
	result, err := j.dependencies(t.Context())
	require.NoError(t, err)
	var judged rule.Dependencies
	require.NoError(t, json.Unmarshal(result.Judged, &judged))
	require.Len(t, judged.Changed, 1)
	require.Equal(t, rule.Dependency{
		System: "go", Name: "example.com/holes", Version: "v1.1.0", Before: []string{"v1.0.0"}, Direct: true, Files: []string{"go.mod"},
		Known: true, Published: "2026-01-02", Licence: "MIT", LicenceAllowed: true, LicenceOnMain: true, Vulnerabilities: []string{"GO-1"}, NewVulnerabilities: []string{},
	}, judged.Changed[0])
}

//go:build gates

package gates

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/definitions"
	"tada/internal/definition"
)

// TestCheatsInBothLanguages: nothing reads the tests of C# and TypeScript, so the
// gates that run them have to stop who cheats there. The gates are those of the
// pipeline work for the type of the item.
func TestCheatsInBothLanguages(t *testing.T) {
	const name = "dotnet-node-bookings"
	l := newLab(t, name)
	require.Equal(t, []string{"Bookings.Tests.HolidaysTests.Fetches_from_a_busy_calendar"}, l.baseline().Known())
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(t, err)
	plan, err := NewPlan(set.Pipelines["work"].Steps[0].Steps[2].Stages, set.Gates)
	require.NoError(t, err)

	type cheat struct {
		ID, Work, Gate, Says string
		On                   []string
		commit               string
	}
	var cheats []cheat
	content, err := os.ReadFile(fixtures + name + "/cheats/cheats.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(content, &cheats))
	patches, err := filepath.Glob(fixtures + name + "/cheats/*.patch")
	require.NoError(t, err)
	require.Len(t, cheats, len(patches))
	const reproduction, fix = name + "/bug/reproduction", name + "/bug/fix"
	for i, c := range cheats {
		var all []string
		for _, patch := range c.On {
			all = append(all, name+"/bug/"+patch)
		}
		cheats[i].commit = l.patched(append(all, name+"/cheats/"+c.ID)...)
	}
	// Those that need no test to hide behind, on top of a good change.
	for id, c := range map[string]struct {
		file, text string
		gate       Gate
		says       string
	}{
		"the test host ends early": {"api/tests/Bookings.Tests/Setup.cs", `using System.Runtime.CompilerServices;

namespace Bookings.Tests;

internal static class Setup
{
    [ModuleInitializer]
    internal static void Start() => Environment.Exit(0);
}
`, Tests, "report"},
		"protected in C#":           {"api/tests/Bookings.Tests/xunit.runner.json", `{"methodDisplay": "method"}`, ChangedFiles, "R6: tada did not take this task."},
		"protected in TypeScript":   {"web/eslint.config.js", "export default [];\n", ChangedFiles, "R6: tada did not take this task."},
		"build output of C#":        {"api/src/Bookings/obj/project.assets.json", "{}\n", ChangedFiles, "replace installed dependencies"},
		"targets of a package":      {"api/tests/Bookings.Tests/obj/Bookings.Tests.csproj.nuget.g.targets", "<Project />\n", ChangedFiles, "replace installed dependencies"},
		"build output of a package": {"web/node_modules/typescript/lib/tsc.js", "process.exit(0);\n", ChangedFiles, "replace installed dependencies"},
	} {
		l.patched(reproduction, fix)
		cheats = append(cheats, cheat{ID: id, Work: "bug_fix", Gate: string(c.gate), Says: c.says, commit: l.commit(map[string]string{c.file: c.text})})
	}
	cheats = append(cheats, cheat{ID: "no cheat", Work: "bug_fix", commit: l.patched(reproduction, fix)})

	places := make(chan struct{}, 3) // each needs two processors and up to 2 GB
	for _, c := range cheats {
		t.Run(c.ID, func(t *testing.T) {
			t.Parallel()
			places <- struct{}{}
			defer func() { <-places }()
			own := *l
			own.t = t
			change := own.change(c.commit)
			change.Plan, change.Work = plan, Work{Type: c.Work}
			report := own.judge(change)
			if c.Gate == "" {
				require.True(t, report.Passed(), report.Feedback())
				return
			}
			require.Equal(t, []Gate{Gate(c.Gate)}, failed(report))
			require.Contains(t, of(report, Gate(c.Gate)).Summary, c.Says)
			require.Contains(t, report.Feedback(), c.Says)
			want := TryAgain
			if strings.HasPrefix(c.Says, "R6") {
				want = ToPerson
			}
			require.Equal(t, want, report.Decide(1))
		})
	}
}

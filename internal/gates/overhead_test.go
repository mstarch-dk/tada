//go:build gates

package gates

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestOverhead measures what tada adds to the commands of a project in one
// round of the gates: sandboxes, copies of the files, the scan for secrets and
// storing the results. It does not depend on how long the tests of a project take.
func TestOverhead(t *testing.T) {
	l := newLab(t, "go-stockroom")
	good := l.patched("go-stockroom/bug/reproduction", "go-stockroom/bug/fix")
	l.baseline()
	var overhead, scan []time.Duration
	for range 3 {
		change := l.change(good)
		began := time.Now()
		report, err := l.runner.Run(t.Context(), change)
		took := time.Since(began)
		require.NoError(t, err)
		require.True(t, report.Passed(), report.Feedback())
		seconds := map[bool]float64{} // by whether the command is the scan of tada
		for _, result := range report.Results {
			for _, command := range result.Commands {
				seconds[result.Gate == Secrets] += command.Seconds
			}
		}
		project := time.Duration(seconds[false] * float64(time.Second))
		overhead = append(overhead, took-project)
		scan = append(scan, time.Duration(seconds[true]*float64(time.Second)))
		t.Logf("round %v, commands of the project %v, tada %v", took.Round(time.Millisecond), project.Round(time.Millisecond), (took - project).Round(time.Millisecond))
	}
	slices.Sort(overhead)
	slices.Sort(scan)
	load, _ := os.ReadFile("/proc/loadavg")
	t.Logf("tada: median %v, most %v; of this the scan for secrets %v; load %s", overhead[1].Round(time.Millisecond), overhead[2].Round(time.Millisecond), scan[1].Round(time.Millisecond), load)
}

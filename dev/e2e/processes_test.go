//go:build e2e

package e2e

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNoFinishedProcessesStay: when git fails, it leaves its helper behind, and
// the first process of the container must collect it. Otherwise the container
// has no room for new processes one day.
func TestNoFinishedProcessesStay(t *testing.T) {
	for _, service := range []string{"integrations", "orchestrator-worker"} {
		t.Run(service, func(t *testing.T) {
			sh := func(script string) (string, error) {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				command := strings.Fields(strings.ReplaceAll(env(t, "IN_SERVICE"), "SERVICE", service))
				out, err := exec.CommandContext(ctx, command[0], append(command[1:], "sh", "-c", script)...).CombinedOutput()
				return string(out), err
			}
			// Nothing listens on this port. In /src, git can refuse to start.
			out, err := sh("cd /tmp; for i in 1 2 3 4 5; do git ls-remote http://127.0.0.1:9/none.git; done 2>&1; true")
			require.NoError(t, err, out)
			require.Equal(t, 5, strings.Count(out, "unable to access"), out)
			// Those of its own work may be there for a moment.
			assert.EventuallyWithT(t, func(c *assert.CollectT) {
				out, err := sh(`grep -l "^State:.Z" /proc/[0-9]*/status 2>/dev/null; true`)
				assert.NoError(c, err, out)
				assert.Empty(c, out, "finished processes that nobody collects")
			}, 15*time.Second, time.Second)
		})
	}
}

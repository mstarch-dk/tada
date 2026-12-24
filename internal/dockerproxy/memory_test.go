package dockerproxy

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/sandbox/docker"
)

func TestUsedUp(t *testing.T) {
	own, server, other := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	log := filepath.Join(t.TempDir(), "memory-log")
	require.NoError(t, os.WriteFile(log, []byte("own "+own+"\nserver "+server+"\n"), 0o600))
	for _, test := range []struct{ log, id, want string }{
		{log, own, docker.OwnLimit},
		{log, server, docker.ServerFull},
		{log, other, ""},
		{log + ".missing", own, ""}, // the worker says that nobody knows
		{"", own, ""},               // a machine that records nothing
	} {
		p := &Proxy{MemoryLog: test.log}
		err := p.usedUp(url.Values{"filters": {`{"label":{"x":true},"name":{"` + docker.AskMemory + test.id + `":true}}`}})
		if test.want == "" {
			assert.NoError(t, err)
			continue
		}
		var refused refusal
		require.ErrorAs(t, err, &refused)
		assert.Equal(t, http.StatusForbidden, refused.status)
		assert.Contains(t, err.Error(), test.want)
	}
}

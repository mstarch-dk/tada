package docker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNewRefuses: without each limit, or without the gVisor that is required, no
// sandbox starts. A real daemon has them all, so a script plays one that has not.
func TestNewRefuses(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	const good = `{"Runtimes":{"runsc":{}},"MemoryLimit":true,"SwapLimit":true,"CPUCfsQuota":true,"PidsLimit":true,"MemTotal":64000000000}`
	for name, test := range map[string]struct{ info, kernel, want string }{
		"good":                  {good, "Linux version 4.4.0 gVisor", ""},
		"no gVisor":             {good, "Linux version 6.6.87", "gVisor is required"},
		"no runtime":            {`{"Runtimes":{"runc":{}}}`, "", `no runtime "runsc"`},
		"no limit on swap":      {`{"Runtimes":{"runsc":{}},"MemoryLimit":true,"CPUCfsQuota":true,"PidsLimit":true,"MemTotal":64000000000}`, "", "cannot limit memory, swap"},
		"no limit on processes": {`{"Runtimes":{"runsc":{}},"MemoryLimit":true,"SwapLimit":true,"CPUCfsQuota":true,"MemTotal":64000000000}`, "", "cannot limit memory, swap"},
		"a small machine":       {`{"Runtimes":{"runsc":{}},"MemoryLimit":true,"SwapLimit":true,"CPUCfsQuota":true,"PidsLimit":true,"MemTotal":1000}`, "", "sandboxes leave"},
		"no JSON":               {"x", "", "docker info"},
	} {
		t.Run(name, func(t *testing.T) {
			script := "#!/bin/sh\nif [ \"$1\" = info ]; then echo '" + test.info + "'; else echo '" + test.kernel + "'; fi\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o700))
			_, err := New(t.Context(), Config{Namespace: "ns", Runtime: "runsc", RequireGVisor: true, Image: "i", Network: "n"})
			if test.want == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, test.want)
			}
		})
	}
}

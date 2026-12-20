//go:build scan

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An SSH server that can accept the wrong key: GO-2024-3321, CVE-2024-45337,
// critical, fixed in golang.org/x/crypto v0.31.0.
const (
	seededID      = "CVE-2024-45337"
	seededModule  = "golang.org/x/crypto"
	seededVersion = "v0.30.0"
	seededProgram = `package main

import (
	"net"

	"golang.org/x/crypto/ssh"
)

func main() {
	connection, _ := net.Pipe()
	_, _, _, _ = ssh.NewServerConn(connection, &ssh.ServerConfig{
		PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { return nil, nil },
	})
}
`
)

// TestSeeded shows that `make scan` would find a vulnerable dependency, both in
// the modules and in an image. It is made in a temporary directory, so that no
// vulnerable version is ever written in this repository's go.mod.
func TestSeeded(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	run := func(name string, args ...string) string {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64", "GOFLAGS=-mod=mod")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return string(out)
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte(seededProgram), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM scratch\nCOPY seeded /seeded\n"), 0o644))
	run("go", "mod", "init", "seeded")
	run("go", "get", seededModule+"@"+seededVersion)

	t.Run("module", func(t *testing.T) {
		var report strings.Builder
		err := scanModules(ctx, dir, &report)
		var exit *exec.ExitError
		require.ErrorAs(t, err, &exit)
		assert.Equal(t, 3, exit.ExitCode(), "3 means that govulncheck found something; others are failures")
		assert.Contains(t, report.String(), "GO-2024-3321")
	})

	t.Run("image", func(t *testing.T) {
		const image = "tada-seeded:scan"
		run("go", "build", "-o", "seeded", ".")
		run("docker", "build", "--quiet", "--platform", platform, "--tag", image, ".")
		t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", image).Run() })

		file := filepath.Join(dir, "seeded.spdx.json")
		require.NoError(t, writeSBOM(ctx, "docker:"+image, file))
		findings, err := scanSBOM(ctx, file)
		require.NoError(t, err)
		for _, role := range []string{roleOwn, rolePlatform} {
			seeded := sbom{name: "seeded", role: role}
			urgent, _ := triage(seeded, findings, nil, map[acceptance]bool{})
			assert.True(t, has(urgent, seededID), "%s: %v", role, urgent)

			accepted := []acceptance{{seededID, "seeded"}}
			urgent, _ = triage(seeded, findings, accepted, map[acceptance]bool{})
			assert.False(t, has(urgent, seededID), "%s: an accepted finding is still reported", role)
		}
	})
}

func has(findings []finding, id string) bool {
	for _, f := range findings {
		if f.id == id {
			return true
		}
		for _, alias := range f.aliases {
			if alias == id {
				return true
			}
		}
	}
	return false
}

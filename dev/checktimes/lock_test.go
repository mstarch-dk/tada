package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestPlacesForSuites shows that dev/lock.sh lets as many suites run as
// TADA_SUITES says and makes the next one wait, that quick checks have places of
// their own, that a script inside a suite needs no second place, that a killed
// suite gives its place back, and that the time recorder reads the wait.
func TestPlacesForSuites(t *testing.T) {
	home := t.TempDir()
	kind := "suite"
	lock := func(args ...string) *exec.Cmd {
		cmd := exec.Command("../lock.sh", append([]string{kind}, args...)...)
		for _, one := range os.Environ() {
			// The test itself can run inside a suite.
			if !strings.HasPrefix(one, "TADA_") && !strings.HasPrefix(one, "HOME=") {
				cmd.Env = append(cmd.Env, one)
			}
		}
		cmd.Env = append(cmd.Env, "HOME="+home, "TADA_SUITES=2")
		return cmd
	}
	// hold starts a suite that runs until its input closes.
	hold := func(name string) (*exec.Cmd, func()) {
		started := filepath.Join(home, name)
		cmd := lock("sh", "-c", `../lock.sh "$1" touch "$0" && read -r _`, started, kind)
		in, err := cmd.StdinPipe()
		require.NoError(t, err)
		require.NoError(t, cmd.Start())
		t.Cleanup(func() { _ = in.Close(); _ = cmd.Wait() })
		require.Eventually(t, func() bool { _, err := os.Stat(started); return err == nil }, 10*time.Second, 10*time.Millisecond)
		return cmd, func() { _ = in.Close() }
	}
	first, _ := hold("first")
	_, endSecond := hold("second")

	// A quick check does not wait for the suites, and has places of its own.
	kind = "quick"
	out, err := lock("true").CombinedOutput()
	require.NoError(t, err, string(out))
	require.Empty(t, string(out))
	_, endQuick := hold("quick")
	hold("quick too")

	waits := func(release func()) {
		t.Helper()
		var said bytes.Buffer
		p := &parser{now: time.Now}
		third := lock("true")
		third.Stderr = &tee{to: &said, parse: p.line}
		require.NoError(t, third.Start())
		ended := make(chan error, 1)
		go func() { ended <- third.Wait() }()
		select {
		case err := <-ended:
			t.Fatalf("the third suite did not wait: %v\n%s", err, said.String())
		case <-time.After(1500 * time.Millisecond):
		}
		release()
		select {
		case err := <-ended:
			require.NoError(t, err, said.String())
		case <-time.After(10 * time.Second):
			_ = third.Process.Kill()
			t.Fatal("the third suite did not get the free place")
		}
		require.Contains(t, said.String(), "2 in use")
		require.GreaterOrEqual(t, p.result(100).WaitSeconds, 1.0)
	}
	waits(endQuick)
	kind = "suite"
	waits(endSecond)

	hold("again")
	waits(func() { require.NoError(t, first.Process.Kill()) })
}

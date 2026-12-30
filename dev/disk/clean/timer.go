package clean

import (
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed *.go
var source embed.FS

// Version changes with every change of this package.
func Version() string {
	sum := sha256.New()
	files, _ := source.ReadDir(".") // embedded, in the order of their names
	for _, file := range files {
		if strings.HasSuffix(file.Name(), "_test.go") {
			continue
		}
		content, _ := source.ReadFile(file.Name())
		_, _ = fmt.Fprintf(sum, "%s %d\n%s", file.Name(), len(content), content)
	}
	return fmt.Sprintf("%x", sum.Sum(nil))[:12]
}

const timerName = "tada-disk.timer"

const timerUnit = `[Unit]
Description=Keep the build caches of tada's development under a fixed size, every hour

[Timer]
OnCalendar=hourly
# After a time in which the machine was off, at once.
Persistent=true

[Install]
WantedBy=timers.target
`

func serviceUnit(program, path string, environment []string) string {
	var b strings.Builder
	b.WriteString("# Written by make disk-timer in tada.\n[Unit]\nDescription=Keep the build caches of tada's development under a fixed size\n\n[Service]\nType=oneshot\n")
	fmt.Fprintf(&b, "ExecStart=\"%s\" clean\n", program)
	for _, one := range append([]string{"PATH=" + path}, environment...) {
		fmt.Fprintf(&b, "Environment=\"%s\"\n", strings.ReplaceAll(one, "%", "%%"))
	}
	b.WriteString("Nice=19\nIOSchedulingClass=idle\nTimeoutStartSec=30min\n")
	return b.String()
}

type timerFiles struct{ program, service, timer string }

func filesOfTimer() (timerFiles, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return timerFiles{}, err
	}
	units := filepath.Join(home, ".config", "systemd", "user")
	return timerFiles{
		filepath.Join(home, ".local", "share", "tada", "disk"),
		filepath.Join(units, "tada-disk.service"), filepath.Join(units, timerName),
	}, nil
}

// InstallTimer copies this program out of the worktree and starts the timer.
func InstallTimer(ctx context.Context, out io.Writer) error {
	if _, err := This(io.Discard); err != nil {
		return err // a setting that the timer could not read either
	}
	if _, err := run(ctx, "systemctl", "--user", "show-environment"); err != nil {
		return fmt.Errorf("the timer needs systemd for your user; without it, make disk-clean and the checks still clean up: %w", err)
	}
	files, err := filesOfTimer()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	content, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	path := "/usr/local/bin:/usr/bin:/bin"
	if program, err := exec.LookPath("go"); err == nil {
		path = filepath.Dir(program) + ":" + path
	}
	var environment []string
	for name := range settings {
		if value := os.Getenv(name); value != "" {
			environment = append(environment, name+"="+value)
		}
	}
	slices.Sort(environment)
	for _, one := range []struct {
		name    string
		content []byte
		mode    os.FileMode
	}{
		{files.program, content, 0o755},
		{files.service, []byte(serviceUnit(files.program, path, environment)), 0o644},
		{files.timer, []byte(timerUnit), 0o644},
	} {
		if err := replace(one.name, one.content, one.mode); err != nil {
			return err
		}
	}
	if _, err := run(ctx, "systemctl", "--user", "daemon-reload"); err != nil {
		return err
	}
	if _, err := run(ctx, "systemctl", "--user", "enable", "--now", timerName); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "The clean-up runs every hour. See: systemctl --user list-timers, and ~/.cache/tada/disk.log\n")
	return err
}

// replace writes a file beside the old one first, because the old program can run.
func replace(name string, content []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(name+".new", content, mode); err != nil {
		return err
	}
	return os.Rename(name+".new", name)
}

// RemoveTimer takes away what InstallTimer made.
func RemoveTimer(ctx context.Context) error {
	files, err := filesOfTimer()
	if err != nil {
		return err
	}
	if _, err := os.Stat(files.timer); err == nil {
		if _, err := run(ctx, "systemctl", "--user", "disable", "--now", timerName); err != nil {
			return err
		}
	}
	for _, name := range []string{files.timer, files.service, files.program} {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	_, err = run(ctx, "systemctl", "--user", "daemon-reload")
	return err
}

// TimerProblem says what is wrong with the timer, or nothing. The caller gives
// the way to run a command.
func TimerProblem(run func(name string, args ...string) (string, error)) string {
	files, err := filesOfTimer()
	if err != nil {
		return err.Error()
	}
	if out, err := run("systemctl", "--user", "is-active", timerName); err != nil || strings.TrimSpace(out) != "active" {
		return "not installed or stopped"
	}
	// This command fails when the service is well.
	if _, err := run("systemctl", "--user", "is-failed", "tada-disk.service"); err == nil {
		return "its last clean-up failed, see ~/.cache/tada/disk.log"
	}
	out, err := run(files.program, "version")
	switch {
	case err != nil:
		return "its program does not start: " + err.Error()
	case strings.TrimSpace(out) != Version():
		return "its program is another version than this checkout"
	}
	return ""
}

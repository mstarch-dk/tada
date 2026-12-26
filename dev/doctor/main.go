// Command doctor checks that this machine can run the local tada stack. It is
// run by `make doctor` and exits with status 1 if the core profile cannot run.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func main() {
	osRelease, _ := os.ReadFile("/proc/sys/kernel/osrelease") // absent outside Linux
	s := system{osRelease: string(osRelease), run: run, bind: bind, diskFree: diskFree}
	results, advice := diagnose(s)
	if !report(os.Stdout, s, results, advice) {
		os.Exit(1)
	}
}

// report prints the results and returns false if any check failed.
func report(w io.Writer, s system, results []result, advice string) bool {
	var b strings.Builder
	if s.isWSL2() {
		b.WriteString("Environment: WSL2\n\n")
	}
	count := map[level]int{}
	for _, r := range results {
		count[r.level]++
		fmt.Fprintf(&b, "%-4s  %-21s %s\n", r.level, r.name, r.detail)
		if r.fix != "" {
			fmt.Fprintf(&b, "      -> %s\n", r.fix)
		}
	}
	if advice != "" {
		fmt.Fprintf(&b, "\n%s\n", advice)
	}
	fmt.Fprintf(&b, "\n%d failed, %d warnings. ", count[fail], count[warn])
	if count[fail] > 0 {
		b.WriteString("The core profile cannot run until the failures are fixed.\n")
	} else {
		b.WriteString("The core profile can run.\n")
	}
	_, _ = io.WriteString(w, b.String())
	return count[fail] == 0
}

func run(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	switch {
	case err == nil:
		return stdout.String(), nil
	case errors.Is(err, exec.ErrNotFound):
		return "", fmt.Errorf("%s is not installed (%w)", name, exec.ErrNotFound)
	case ctx.Err() != nil:
		return "", fmt.Errorf("%s did not answer within 15 seconds", name)
	}
	if line, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); line != "" {
		return "", errors.New(line)
	}
	return "", err
}

func bind(port int) error {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	return l.Close()
}

func diskFree(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil //nolint:gosec // the size of a block is above zero
}

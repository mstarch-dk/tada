// Command supplychain looks after what tada is built from and runs on: images,
// Go modules, tools and GitHub Actions (threat T16). The make targets scan,
// sbom, updates, supply-chain and supply-chain-due run it; docs/supply-chain.md
// says when and who acts. That every image is pinned is checked by its unit test.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"time"
)

const usage = `usage: supplychain <command>, from the root of the repository

  sbom             write an SBOM for each image of the pilot to sbom/
  scan             look for known vulnerabilities in the modules and those images
  updates [apply]  propose newer versions; apply writes the small ones to the files
  round            scan and updates, and record the date when the scan passes
  due              fail when the last round is too long ago
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := command(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "supplychain:", err)
		os.Exit(1)
	}
}

func command(ctx context.Context, args []string) error {
	now := time.Now()
	switch strings.Join(args, " ") {
	case "sbom":
		_, err := writeSBOMs(ctx)
		return err
	case "scan":
		return scan(ctx, now)
	case "updates":
		return updates(ctx, now, false)
	case "updates apply":
		return updates(ctx, now, true)
	case "round":
		return round(ctx, now)
	case "due":
		content, err := os.ReadFile(lastRoundFile)
		if err != nil {
			return err
		}
		return due(string(content), now)
	}
	return fmt.Errorf("unknown command %q\n%s", strings.Join(args, " "), strings.TrimSpace(usage))
}

const (
	lastRoundFile = "dev/supplychain/last-round.txt"
	roundEvery    = 7 * 24 * time.Hour
	roundLimit    = 14 * 24 * time.Hour
)

// round does the weekly work. It shows the updates also when the scan fails,
// because an update is often the answer.
func round(ctx context.Context, now time.Time) error {
	if err := errors.Join(scan(ctx, now), updates(ctx, now, false)); err != nil {
		return fmt.Errorf("%w\nthe round does not count until this is solved", err)
	}
	fmt.Printf("\nThe next round is on %s. Commit %s with what you changed.\n", now.Add(roundEvery).Format(time.DateOnly), lastRoundFile)
	return os.WriteFile(lastRoundFile, []byte(now.Format(time.DateOnly)+"\n"), 0o644)
}

// due fails when the weekly round was forgotten.
func due(content string, now time.Time) error {
	last, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(content), now.Location())
	if err != nil {
		return fmt.Errorf("%s: %w", lastRoundFile, err)
	}
	if age := now.Sub(last); age > roundLimit {
		return fmt.Errorf("the last round was on %s, more than %d days ago: run `make supply-chain`, see docs/supply-chain.md",
			last.Format(time.DateOnly), int(roundLimit.Hours()/24))
	}
	fmt.Printf("ok    the last round was on %s, the next is due on %s\n", last.Format(time.DateOnly), last.Add(roundEvery).Format(time.DateOnly))
	return nil
}

// tool returns the pinned tool that make passes in a variable such as CRANE.
func tool(name string) string {
	if path := os.Getenv(strings.ToUpper(name)); path != "" {
		return path
	}
	return name
}

// output runs a command and returns what it prints.
func output(ctx context.Context, name string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// Command env-builder builds the environment of a repository and reports how
// well it works. It is a job and not a service: it ends when it is done.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"tada/internal/environment"
	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
)

const usage = `usage: env-builder <command> [options] <name>

  build    build a snapshot of the default branch and print its image
  report   build a snapshot, run everything several times and write a report

The names are the files in definitions/environments. Options:
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "env-builder:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) (err error) {
	flags := flag.NewFlagSet("env-builder", flag.ContinueOnError)
	commit := flags.String("commit", "", "a commit on the default branch; empty for its tip")
	fixtures := flags.String("fixtures", "", "directory made by dev/fixtures/build.sh, for a fixture")
	rounds := flags.Int("rounds", 4, "how often the report runs everything")
	out := flags.String("out", "", "file for the report; empty for the standard output")
	gitleaks := flags.String("gitleaks", "gitleaks", "the command gitleaks, for the report")
	agent := flags.String("agent", "", "name and tag of the image of the agent, to put /opt/tada in the snapshot; empty for none")
	flags.Usage = func() {
		_, _ = fmt.Fprint(flags.Output(), usage)
		flags.PrintDefaults()
	}
	if len(args) == 0 || (args[0] != "build" && args[0] != "report") {
		flags.Usage()
		return errors.New("want the command build or report")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("want one name")
	}
	spec, err := environment.Load(flags.Arg(0))
	if err != nil {
		return err
	}
	var address string
	if name, ok := strings.CutPrefix(spec.Repository, "fixture:"); ok {
		if address, err = filepath.Abs(filepath.Join(*fixtures, name)); err != nil {
			return err
		}
	}

	// As for the sandboxes of runs, see docs/environments.md.
	runtime := cmp.Or(os.Getenv("SANDBOX_RUNTIME"), "runsc")
	config := docker.Config{
		Host: os.Getenv("SANDBOX_HOST"), Namespace: cmp.Or(os.Getenv("SANDBOX_NAMESPACE"), "env-builder"),
		Runtime: runtime, RequireGVisor: runtime != "runc",
		Image: os.Getenv("SANDBOX_IMAGE"), Network: os.Getenv("SANDBOX_NETWORK"),
		Services: map[string]docker.Service{
			sandbox.PackageMirror: {Port: 8080, Target: cmp.Or(os.Getenv("PACKAGE_MIRROR"), "package-mirror:8080")},
		},
	}
	provider, err := docker.New(ctx, config)
	if err != nil {
		return err
	}
	// Two jobs can run at the same time, so this removes only what is too old.
	if _, err := sandbox.Sweep(ctx, provider, func(string) bool { return true }); err != nil {
		return err
	}

	dir, err := os.MkdirTemp("", "tada-env-builder-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	source, err := environment.Fetch(ctx, dir, spec, address)
	if err != nil {
		return err
	}
	started := time.Now()
	builder := environment.Builder{Provider: provider, Images: environment.Images{Host: config.Host, Agent: *agent}}
	snapshot, err := builder.Build(ctx, spec, source, *commit)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "built %s at %s in %s\n", spec.Name, snapshot.Commit, time.Since(started).Round(time.Second))
	if args[0] == "build" {
		fmt.Println(snapshot.Image)
		return nil
	}

	assessment := environment.Assessment{
		Provider: provider, Runtime: runtime, Rounds: *rounds, Gitleaks: *gitleaks,
		GitHub: environment.GitHub{Token: os.Getenv("GITHUB_TOKEN")},
	}
	report, err := assessment.Assess(ctx, snapshot, source)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%s: %s\n", spec.Name, report.Verdict())
	if *out == "" {
		_, err = fmt.Print(report.Markdown())
		return err
	}
	return os.WriteFile(*out, []byte(report.Markdown()), 0o644) //nolint:gosec // a report is for everybody
}

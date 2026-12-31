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
	"slices"
	"strings"
	"syscall"
	"time"

	"tada/internal/environment"
	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
)

const usage = `usage: env-builder <command> [options] <name>

  build     build a snapshot of the default branch and print its image
  report    build a snapshot, run everything several times and write a report
  toolchain build the image with the toolchains and system libraries of one or
            more names, and print it; a cluster needs it in its registry
  publish   in a cluster: build snapshots of the default branches and publish
            them in the registry, for each name whose newest one is older
  withdraw  delete a snapshot of the registry, by its image; the newest of the
            others then takes its place

The names are the files in definitions/environments. build, report and
toolchain use Docker; publish and withdraw are configured with variables (docs/environments.md).
Options:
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
	out := flags.String("out", "", "file for the report; empty for the standard output")
	gitleaks := flags.String("gitleaks", "gitleaks", "the command gitleaks, for the report")
	agent := flags.String("agent", "", "name and tag of the image of the agent, to put /opt/tada in the snapshot; empty for none")
	flags.Usage = func() {
		_, _ = fmt.Fprint(flags.Output(), usage)
		flags.PrintDefaults()
	}
	if len(args) == 0 || !slices.Contains([]string{"build", "report", "toolchain", "publish", "withdraw"}, args[0]) {
		flags.Usage()
		return errors.New("want the command build, report, toolchain, publish or withdraw")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	switch args[0] {
	case "publish":
		return publish(ctx, os.Getenv, flags.Args())
	case "toolchain":
		return toolchains(ctx, os.Getenv("SANDBOX_HOST"), flags.Args())
	case "withdraw":
		if flags.NArg() != 1 {
			return errors.New("want one image")
		}
		return withdraw(ctx, os.Getenv, flags.Arg(0))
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
	builder := environment.Builder{Provider: provider, Store: environment.Images{Host: config.Host, Agent: *agent}}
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
		Provider: provider, Runtime: runtime, Gitleaks: *gitleaks,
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
	return os.WriteFile(*out, []byte(report.Markdown()), 0o644)
}

// toolchains builds the images that snapshots begin with, each one once.
func toolchains(ctx context.Context, host string, names []string) error {
	if len(names) == 0 {
		return errors.New("want one or more names")
	}
	seen := map[string]bool{}
	for _, name := range names {
		spec, err := environment.Load(name)
		if err != nil {
			return err
		}
		image, err := environment.Images{Host: host}.BuildToolchain(ctx, spec)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if !seen[image] {
			fmt.Println(image)
		}
		seen[image] = true
	}
	return nil
}

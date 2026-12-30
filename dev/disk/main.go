// Command disk keeps the development machine from running out of disk space:
// it limits the build caches of Go and Docker, and deletes old images of tada.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"tada/dev/disk/clean"
)

const usage = `usage: disk <command>

  clean        clean up now; DRY=1 only shows what would go
  timer        install this program and the hourly timer; REMOVE=1 takes both away
  version      show which version of the source this is`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := command(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "disk:", err)
		stop()
		os.Exit(1)
	}
}

func command(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	switch args[0] {
	case "clean":
		m, err := clean.This(os.Stdout)
		if err != nil {
			return err
		}
		m.Dry = os.Getenv("DRY") != ""
		return m.Clean(ctx)
	case "timer":
		if os.Getenv("REMOVE") != "" {
			return clean.RemoveTimer(ctx)
		}
		return clean.InstallTimer(ctx, os.Stdout)
	case "version":
		fmt.Println(clean.Version())
		return nil
	}
	return errors.New(usage)
}

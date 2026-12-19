// Command baseline runs an existing agent, OpenHands, on one task in an
// isolated container, for phase 0.5 (TASK-6). See README.md.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: baseline run|stop|proxy|fake ...")
		os.Exit(2)
	}
	var err error
	switch args := os.Args[2:]; os.Args[1] {
	case "run":
		err = runCommand(ctx, args)
	case "stop":
		err = stopCommand(ctx, args)
	case "proxy": // in its container
		err = proxyCommand(args)
	case "fake": // in its container
		err = fakeCommand(args)
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "baseline:", err)
		os.Exit(1)
	}
}

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"tada/dev/disk/clean"
)

// parentVariable gives a check the record of the make check that starts it.
const parentVariable = "TADA_CHECK_PARENT"

// run runs a target and records it. What goes wrong with the record is only
// printed: the exit code is always that of the check.
func run(target string) (int, error) {
	if err := makeRoom(); err != nil {
		return 1, err
	}
	start := time.Now()
	one := record{
		ID: strconv.FormatInt(start.UnixNano(), 36) + "-" + strconv.Itoa(os.Getpid()), Parent: os.Getenv(parentVariable),
		Source: live, Check: target, Args: arguments(target, os.Getenv), Start: start.UTC(),
	}
	// Before the check, because the branch can change while it runs.
	problem := one.describe(".")

	code, result, found, err := runMake(one)
	one.Seconds = time.Since(start).Seconds()
	one.Result, one.measured = result, found
	if problem == nil {
		var name string
		if name, problem = file("."); problem == nil {
			problem = one.save(name)
		}
	}
	if problem != nil {
		fmt.Fprintln(os.Stderr, "checktimes: the time of this check is not recorded:", problem)
	}
	return code, err
}

// makeRoom cleans up when the disk is nearly full, before a check that somebody
// starts, and not again before each check in it.
func makeRoom() error {
	if os.Getenv(parentVariable) != "" || os.Getenv("CI") != "" || os.Getenv("TADA_DISK_CHECK") == "no" {
		return nil
	}
	machine, err := clean.This(os.Stderr)
	if err != nil {
		return err
	}
	return machine.Guard(context.Background())
}

func runMake(one record) (code int, result string, found measured, err error) {
	start := time.Now()
	p := &parser{now: time.Now}
	parse := p.line
	if containers[one.Check] {
		parse = nil // the checks in it read their own output
	}
	cmd := exec.Command("make", "--no-print-directory", "-f", "Makefile", one.Check)
	cmd.Env = append(os.Environ(), parentVariable+"="+one.ID)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, &tee{to: os.Stdout, parse: parse}, &tee{to: os.Stderr, parse: parse}
	// A process that a check leaves behind can keep the output open.
	cmd.WaitDelay = 5 * time.Second

	// With SIGPIPE, for when nobody reads the output any more.
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGPIPE)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		return 1, failed, measured{}, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	stopped := false
	for {
		select {
		case s := <-signals:
			stopped = true
			if s != syscall.SIGPIPE {
				_ = cmd.Process.Signal(s)
			}
			continue
		case err = <-done:
		}
		break
	}

	found = p.result(time.Since(start).Seconds())
	code = cmd.ProcessState.ExitCode()
	var exit *exec.ExitError
	if errors.As(err, &exit) || errors.Is(err, exec.ErrWaitDelay) || stopped {
		err = nil // make said what went wrong
	}
	switch {
	case stopped:
		return max(code, 1), interrupted, found, err
	case code < 0: // killed by a signal
		return 1, interrupted, found, err
	case code > 0 || err != nil:
		return max(code, 1), failed, found, err
	}
	return 0, passed, found, nil
}

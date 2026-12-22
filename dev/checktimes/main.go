// Command checktimes records how long the local checks take and shows the
// totals. GNUmakefile sends every check through it.
package main

import (
	"errors"
	"fmt"
	"os"
)

const usage = `usage: checktimes <command>, from the root of the repository

  run <target>  run a target of the Makefile and record how long it took
  report        show the totals; TASK=21.7 and SINCE=2026-12-20 limit them`

func main() {
	code, err := command(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "checktimes:", err)
	}
	os.Exit(code)
}

func command(args []string) (int, error) {
	switch {
	case len(args) == 2 && args[0] == "run":
		return run(args[1])
	case len(args) == 1 && args[0] == "report":
		if err := report(os.Stdout, os.Getenv("TASK"), os.Getenv("SINCE")); err != nil {
			return 1, err
		}
		return 0, nil
	}
	return 2, errors.New(usage)
}

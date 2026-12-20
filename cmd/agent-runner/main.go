// Command agent-runner is tada's part of a sandbox with an agent: it is the
// main process, prepares the workspace, and passes requests of
// orchestrator-worker to the agent. See internal/agentrunner.
package main

import (
	"fmt"
	"os"

	"tada/internal/agentrunner"
)

var version = "dev"

func main() {
	if err := agentrunner.Main(version, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "agent-runner:", err)
		os.Exit(1)
	}
}

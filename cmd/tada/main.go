// Command tada is the tada command-line client.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"connectrpc.com/connect"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// command is one thing that the client can do. args has what follows its name.
type command struct {
	name  string // can be two words
	usage string // what follows the name
	help  string
	args  int // the least number of arguments
	run   func(ctx context.Context, args []string) error
}

var commands = []command{
	{"login", "[--dev viewer|operator|approver|admin]", "log in with GitHub; --dev only works with a development server", 0, login},
	{"logout", "", "end the session", 0, logout},
	{"whoami", "", "show who you are and your roles", 0, whoami},
	{"people", "", "list everybody who tried to log in, with their id", 0, people},
	{"role grant", "<person id> <role>", "give a person a role: viewer, operator, approver or admin", 2, grantRole},
	{"role revoke", "<person id> <role>", "take a role away, from the next request on", 2, revokeRole},
	{"run", "[flags] <owner/name> <file>", "fix the bug that a file describes, and follow the run; its first line is the title. tada run -h shows the flags", 1, startRun},
	{"review", "<run id>", "show the change of a run and everything that you need to decide about it", 1, reviewChange},
	{"transcript", "<run id>", "show what the agents of a run said and did; tada records that you read it", 1, showTranscript},
	{"approve", "<run id> <tree> [reason]", "allow tada to open a pull request on GitHub for exactly this tree; needs the role approver", 2, approveChange},
	{"reject", "<run id> <tree> <reason>", "take the change out of staging, and give the work item to a person; needs the role approver", 3, rejectChange},
	{"status", "", "show which runs work or wait, and what is paused", 0, status},
	{"outcomes", "[owner/name]", "show the revert rate within 30 days of merged changes, and the reverts and blames behind it", 0, outcomes},
	{"stop run", "<run id> <reason>", "end a run at once", 2, stopRun},
	{"stop repository", "<owner/name> <reason>", "end the runs of a repository, and pause it", 2, stopRepository},
	{"stop all", "<reason>", "end every run, and pause everything", 1, stopAll},
	{"resume repository", "<owner/name> <reason>", "let runs of a repository begin again", 2, resumeRepository},
	{"resume all", "<reason>", "end the pause of everything", 1, resumeAll},
	{"version", "", "show the version of this client", 0, func(context.Context, []string) error {
		fmt.Println("tada", version)
		return nil
	}},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tada:", message(err))
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	for _, c := range commands {
		for words := 1; words <= min(2, len(args)); words++ {
			if c.name != strings.Join(args[:words], " ") {
				continue
			}
			if rest := args[words:]; len(rest) >= c.args && !slices.Contains(rest, "--help") {
				return c.run(ctx, rest)
			}
			return fmt.Errorf("usage: tada %s %s", c.name, c.usage)
		}
	}
	fmt.Fprint(os.Stderr, "tada (Think, Architect, Develop, Assure)\n\n")
	for _, c := range commands {
		fmt.Fprintf(os.Stderr, "  tada %s %s\n        %s\n", c.name, c.usage, c.help)
	}
	fmt.Fprintf(os.Stderr, "\nTADA_API is the address of the server, now %s\n", apiURL())
	if len(args) == 0 {
		return errors.New("which command?")
	}
	return fmt.Errorf("there is no command %q", strings.Join(args, " "))
}

// message is an error without the code that connect puts in front of it.
func message(err error) string {
	if c := (*connect.Error)(nil); errors.As(err, &c) {
		if connect.CodeOf(err) == connect.CodeUnauthenticated {
			return c.Message() + " (tada login)"
		}
		return c.Message()
	}
	return err.Error()
}

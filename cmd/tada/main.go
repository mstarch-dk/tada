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
	args  int // the least number of arguments; ownHelp: it counts them itself
	run   func(ctx context.Context, args []string) error
}

// ownHelp marks a command that also shows its flags after --help.
const ownHelp = -1

var commands = append([]command{
	{"login", "[--dev viewer|operator|approver|admin | --assistant]", "log in with GitHub; --dev only works with a development server. --assistant stores the token of an assistant instead, from the standard input", 0, login},
	{"logout", "", "end the session", 0, logout},
	{"whoami", "", "show who you are and your roles", 0, whoami},
	{"people", "", "list everybody who tried to log in, with their id", 0, people},
	{"role grant", "<person id> <role>", "give a person a role: viewer, operator, approver or admin", 2, grantRole},
	{"role revoke", "<person id> <role>", "take a role away, from the next request on", 2, revokeRole},
	{"item", "[--source <address>] <owner/name> <file>", "store the bug that a file describes as a work item; its first line is the title. Nothing starts", 2, newItem},
	{"start", "[flags] <number>", "start a run on an item, such as MR-12, and follow it. The long id of the item works too. tada start -h shows the flags", 1, startItem},
	{"run", "[flags] <owner/name> <file>", "item and start in one: do the work that a file describes, and follow the run. tada run -h shows the flags", 1, startRun},
	{"plan", "[flags] <number> | [flags] <owner/name> <file>", "let an agent turn a specification into an epic with drafts, and follow the run. The specification is an item or a file. Nothing is released. tada plan -h shows the flags", 1, startPlan},
	{"rework", "[flags] <number> [<file>|-]", "let an agent change a plan that nobody has approved, and follow the run. The number is that of the epic or of the specification. The file has your request, or --request has it as a text. As often as you want: the page of the plan shows what each round changed, and there a person approves it. tada rework -h shows the flags", 1, startRework},
	{"follow", "<run id>", "show what happens in a run until it ends or waits for you, and then what became of it; Ctrl-C ends only the following", 1, followRun},
	{"show", "<run id>", "show why a run ended, what it cost, and where its change, transcript and gate results are", 1, showRun},
	{"answer", "[--comment <text>] <run id> <version> [<number>=<answer>]...", "let a run go on that waits for a person: say yes to its plan, or answer the questions of its agent. tada show prints them, with the version. Not for assistants", ownHelp, answerRun},
	{"message", "<run id> <text>|-", "tell the agent of a run something; it reads it before its next step. Counts as steering the run", 2, sendMessage},
	{"interrupt", "<run id> [reason]", "tell the agent of a run to stop; what it changed is kept, and a person gets the work item", 1, interrupt},
	{"review", "[--ask [--yes] | --hand-in <file>] <run id>", "show the change of a run and everything that you need to decide about it. --hand-in stores what your own assistant found, as advice that decides nothing. --ask shows what a review by tada's reviewer would cost, and --ask --yes starts it: findings that block go to the agent, and the result waits for you again", ownHelp, reviewChange},
	{"transcript", "<run id>", "show what the agents of a run said and did; tada records that you read it", 1, showTranscript},
	{"file", "<run id> <number> <new file>", "save a file of a change that the difference does not show, to look at it with another program; tada review has the numbers", 3, saveFile},
	{"approve", "[--unseen <number>] [--not-shown <number>] [--in-spite-of <gate,gate>] <run id> <tree> [reason]", "allow tada to open a pull request on GitHub for exactly this tree; needs the role approver. --unseen confirms files that the difference does not show, and --not-shown acceptance criteria that no test shows. --in-spite-of names the gates that failed and that you accept: the reason is then required, and others see it on the pull request", 2, approveChange},
	{"reject", "<run id> <tree> <reason>", "take the change out of staging, and give the work item to a person; needs the role approver", 3, rejectChange},
	{"status", "", "show which runs work or wait, and what is paused", 0, status},
	{"outcomes", "[owner/name]", "show the revert rate within 30 days of merged changes, and the reverts and blames behind it", 0, outcomes},
	{"scoreboard", "[--days <number>] [owner/name]", "show which models did which work in the last 180 days, how much of it was accepted, and what that cost. It only informs, and changes no model", 0, scoreboard},
	{"failures check", "[--made-up] [owner/name]", "show the failed runs without a class, and a sample of the others, so that a person confirms or corrects them", 0, failuresToCheck},
	{"failures classify", "<run id> <class> [reason]", "say why a run failed; your last word counts. The same class confirms what tada said. Not for assistants", 2, classifyRun},
	{"failures classes", "", "show the classes, and whose cause each one is", 0, failureClasses},
	{"failures", "[--days <number>] [--made-up] [owner/name]", "count the failed runs of the last 30 days by class, model and version of the definitions, and what came of the other runs. --made-up: also runs without a real model", 0, failures},
	{"stop run", "<run id> <reason>", "end a run at once, with its agent and its gates", 2, stopRun},
	{"stop repository", "<owner/name> <reason>", "end the runs of a repository, and pause it", 2, stopRepository},
	{"stop all", "<reason>", "end every run, and pause everything", 1, stopAll},
	{"pause run", "<run id> [reason]", "let a run stop as soon as its work is safe, and wait without a sandbox until somebody lets it go on", 1, pauseRun},
	{"resume run", "<run id> [<message>|-]", "let a paused run go on, or one that a person has taken over, without a change of theirs; its next agent gets the message, which counts as steering the run", 1, resumeRun},
	{"takeover", "<run id> [reason]", "take a run over, and go on with its work yourself: its agent stops, you have its item, and your clone of the product gets a branch with the change so far. Call it in that clone. Counts as steering the run", 1, takeOver},
	{"hand-back", "<run id> [<message>|-]", "give a run back that you have taken over, with your commits on its branch; the gates and the reviewer judge them like the work of an agent", 1, handBack},
	{"resume repository", "<owner/name> <reason>", "let runs of a repository begin again", 2, resumeRepository},
	{"resume all", "<reason>", "end the pause of everything", 1, resumeAll},
	{"unattended allow", "[flags] <owner/name> <reason>", "let a repository work without an approval in tada, while GitHub meets the conditions; needs the role admin. It then counts for runs in the modes auto and plan. tada unattended allow -h shows what you confirm", ownHelp, allowUnattended},
	{"unattended end", "<owner/name> <reason>", "let every change of a repository need an approval again", 2, endUnattended},
	{"unattended", "", "show which repositories may work without an approval, and what is missing", 0, unattended},
	{"repositories add", "[--host <name>] [--forgejo <owner/name>] <owner/name on the product host>", "make a repository known to tada. --host names the product host, if tada has several. Its data level is none, so no model gets its code; needs the role admin. --forgejo names its copy in Forgejo if that has another name", ownHelp, addRepository},
	{"repositories level", "<owner/name> none|eu|standard <reason>", "set which model providers may see the code of a repository, from the next call on, also in active runs; needs the role admin", 3, setDataLevel},
	{"repositories real-model", "<owner/name> allow|refuse <reason>", "say whether a real model may work in the general pipeline (work) in a repository, from the next run on. The data level counts as well; needs the role admin", 3, setRealModel},
	{"repositories checks", "<owner/name>", "show what tada can check in a repository, for each language in it, what a missing capability means for the work, and which required checks of GitHub tada does not cover", 1, repositoryChecks},
	{"repositories", "", "show the repositories that tada knows, and which model providers may see the code of each", 0, listRepositories},
	{"models set", "<role> <model> [<owner/name>]", "let the agents of a role use this model, everywhere or in one repository, from the next run on; needs the role admin", 2, setModel},
	{"models unset", "<role> [<owner/name>]", "take back the model of a role, everywhere or in one repository; needs the role admin", 1, unsetModel},
	{"models", "", "show which model the agents of each role use, and who set it", 0, models},
	{"tools show", "<server>/<tool>", "show everything that an agent sees of a tool, and what was approved before", 1, showTool},
	{"tools approve", "<server>/<tool> <sha256>", "let agents use a tool exactly as tada tools show prints it; needs the role admin", 2, approveTool},
	{"tools block", "<server>/<tool> <reason>", "take the approval of a tool away, from the next call on; needs the role admin", 2, blockTool},
	{"tools", "", "list the tools of the MCP servers, and which of them runs can use", 0, tools},
	{"eval run", "[flags] <directory>", "measure how many wrong and right patches of a suite a reviewer stops. For developers, with `make eval`; tada eval run -h shows the flags", 1, evalRun},
	{"eval check", "[flags] <directory>", "prove the verdicts of a suite with its guard checks", 1, evalCheck},
	{"eval snapshots", "[flags] <directory>", "print the environments of a suite that have to be built first", 1, evalSnapshots},
	{"definitions sign", "--key <file> <directory>", "show what changed on main of platform-config since the last version, and sign it as the next one. Only for the owner, in a clone of that repository", 1, signDefinitions},
	{"backlog import", "--trial <directory> | [flags] <directory>", "bring a project of Backlog.md into the shared backlog, or nothing; needs the role admin. --trial writes nothing, asks no server, and says what tada could not store. A second import changes nothing. Nothing is released", ownHelp, importBacklog},
	{"backlog export", "[flags] <new directory>", "write the shared backlog as files that Backlog.md reads, to read without the server or to leave tada. Not for assistants", ownHelp, exportBacklog},
	{"version", "", "show the version of this client", 0, func(context.Context, []string) error {
		printLine("tada", version)
		return nil
	}},
}, slices.Concat(assistantCommands, backlogCommands)...)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		_, _ = fmt.Fprintln(stderr, "tada:", message(err))
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	// The longer name first: item list is not a repository for item.
	for words := min(2, len(args)); words > 0; words-- {
		for _, c := range commands {
			if c.name != strings.Join(args[:words], " ") {
				continue
			}
			if rest := args[words:]; c.args == ownHelp || len(rest) >= c.args && !slices.Contains(rest, "--help") {
				return c.run(ctx, rest)
			}
			return fmt.Errorf("usage: tada %s %s", c.name, c.usage)
		}
	}
	_, _ = fmt.Fprint(stderr, "tada (Think, Architect, Develop, Assure)\n\n")
	for _, c := range commands {
		_, _ = fmt.Fprintf(stderr, "  tada %s %s\n        %s\n", c.name, c.usage, c.help)
	}
	_, _ = fmt.Fprintf(stderr, "\nTADA_API is the address of the server, now %s\n", apiURL())
	if len(args) == 0 {
		return errors.New("which command?")
	}
	return fmt.Errorf("there is no command %q", strings.Join(args, " "))
}

// message is an error without the code that connect puts in front of it.
func message(err error) string {
	if c := (*connect.Error)(nil); errors.As(err, &c) {
		if tokens, err := readSessions(); err == nil && isAssistantToken(tokens[apiURL()]) {
			return c.Message() // a login or another role is nothing for an assistant
		}
		switch connect.CodeOf(err) {
		case connect.CodeUnauthenticated:
			return c.Message() + " (tada login)"
		case connect.CodePermissionDenied:
			return "refused: " + c.Message() + ". tada whoami shows your roles; an administrator gives one with tada role grant"
		}
		return c.Message()
	}
	return err.Error()
}

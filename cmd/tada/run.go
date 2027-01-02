package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

func runs() (tadav1connect.RunServiceClient, tadav1connect.ControlServiceClient, error) {
	client, address, option, err := connection()
	if err != nil {
		return nil, nil, err
	}
	return tadav1connect.NewRunServiceClient(client, address, option), tadav1connect.NewControlServiceClient(client, address, option), nil
}

// runFlags are those of the commands that start a run.
type runFlags struct {
	set      *flag.FlagSet
	settings *tadav1.RunSettings
	source   *string // only with a work item
	detach   *bool
	request  string // only of a rework
	mode     string // only of a run that changes code, as is work
	work     string
	review   string // the policy, only of a run that changes code
	tellItem bool   // say which item it is: the person gave only its number or its id
}

// newRunFlags returns a pointer, because the flags write into the struct itself.
func newRunFlags(name string, item bool) *runFlags {
	f := &runFlags{set: flag.NewFlagSet("tada "+name, flag.ContinueOnError), settings: &tadav1.RunSettings{}}
	f.set.SetOutput(stderr)
	if name != "item" {
		f.settings.Executor = "openhands"
		f.set.Func("executor", "the `agent`, openhands by default; fake:<script> in a development environment; <role>=<agent> for one role only, as often as needed", forRole(&f.settings.Executor, &f.settings.Executors))
		if name == "run" || name == "start" {
			f.settings.Pipeline = "work"
			f.set.Func("pipeline", "the `pipeline`: work by default, for every type of work, and with an independent reviewer if the review policy asks for one; bug or bugfix for the one that only fixes bugs. work uses a real model only where an administrator allows it: tada repositories shows where", func(name string) error {
				if name == "bug" {
					name = "bugfix"
				}
				f.settings.Pipeline = name
				return nil
			})
			f.set.StringVar(&f.work, "type", "", "the type of work, which you confirm here: bug_fix, small_feature, test_addition or refactoring. The checks go by it. The pipeline work needs it, unless the item was released with one; bugfix does not")
		}
		f.set.Func("model", "another `model` than the one that is set, for this run only; <role>=<model> for a role other than the one that does the work, as often as needed. tada models shows what is set", forRole(&f.settings.Model, &f.settings.Models))
		f.set.StringVar(&f.settings.GatewayMode, "mode", "live", "live, record, fake or replay")
		f.set.Func("script", "the `script` that answers instead of a model, for the mode fake; <role>=<script> for one role only, as often as needed", forRole(&f.settings.FakeScript, &f.settings.FakeScripts))
		f.set.StringVar(&f.settings.RecordedRunId, "recorded-run", "", "the run whose recording answers, for the mode replay")
		if name == "run" || name == "start" {
			f.set.StringVar(&f.mode, "work-mode", "", "where the run waits for you, for as long as you need: auto, nowhere; plan, once the agent has a plan and before the work; manual, also at each question of the agent, and for your approval of the change. In auto and plan, a change that meets its gates becomes a pull request without your approval, if tada unattended shows the repository as allowed. Otherwise the default of the repository: tada item settings")
		}
		if name == "run" || name == "start" {
			f.set.StringVar(&f.review, "review", "", "when the reviewer of tada looks at the change: never; high_risk, if its risk tier is high; always; or by_hand, so that the change waits for you and you go through it with your own assistant. Otherwise the policy of the item or the repository: tada item settings")
		}
		f.detach = f.set.Bool("detach", false, "do not wait for the end")
	}
	if item {
		f.source = f.set.String("source", "", "the address of the issue that the text is from")
	}
	return f
}

// forRole reads <value> for all roles, or <role>=<value> for one.
func forRole(all *string, roles *map[string]string) func(string) error {
	return func(value string) error {
		role, own, ok := strings.Cut(value, "=")
		if !ok {
			*all = value
			return nil
		}
		if role == "" || own == "" {
			return errors.New("want <value> or <role>=<value>")
		}
		if *roles == nil {
			*roles = map[string]string{}
		}
		(*roles)[role] = own
		return nil
	}
}

// parse returns flag.ErrHelp after -h, which is no failure.
func (f *runFlags) parse(args []string, want int, what string) error {
	if err := f.set.Parse(args); err != nil {
		return err
	}
	if f.set.NArg() != want {
		return errors.New(what)
	}
	return nil
}

func helped(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

// startRun makes a work item from a file, starts a run on it and follows it
// until it ends. The text that the person sees in the file is what they accept.
func startRun(ctx context.Context, args []string) error {
	f := newRunFlags("run", true)
	if err := f.parse(args, 2, "want a repository and a file with the text (- for the standard input)"); err != nil {
		return helped(err)
	}
	client, control, err := runs()
	if err != nil {
		return err
	}
	item, err := createItem(ctx, client, f.set.Arg(0), f.set.Arg(1), *f.source)
	if err != nil {
		return err
	}
	return begin(ctx, client, control, item, f)
}

// newItem only stores the work item. tada start begins a run on it.
func newItem(ctx context.Context, args []string) error {
	f := newRunFlags("item", true)
	if err := f.parse(args, 2, "want a repository and a file with the text (- for the standard input)"); err != nil {
		return helped(err)
	}
	if !strings.Contains(f.set.Arg(0), "/") {
		return fmt.Errorf("%q is neither a repository as owner/name nor a command for items; tada shows all commands", f.set.Arg(0))
	}
	client, _, err := runs()
	if err != nil {
		return err
	}
	item, err := createItem(ctx, client, f.set.Arg(0), f.set.Arg(1), *f.source)
	if err != nil {
		return err
	}
	say("work item %s", item)
	say("to start a run on it: tada start %s", item)
	return nil
}

// startItem starts a run on an item that is there already. Its number is unique
// only in its repository; its long id needs none.
func startItem(ctx context.Context, args []string) error {
	f := newRunFlags("start", false)
	repository := f.numberFlag()
	if err := f.parse(args, 1, "want the number of an item, such as MR-12, and the flags before it"); err != nil {
		return helped(err)
	}
	f.tellItem = true
	client, control, err := runs()
	if err != nil {
		return err
	}
	item := f.set.Arg(0)
	if _, err := uuid.Parse(item); err != nil {
		if item, err = itemByNumber(ctx, *repository, item); err != nil {
			return err
		}
	}
	return begin(ctx, client, control, item, f)
}

// numberFlag is the repository of an item that is given by its number.
func (f *runFlags) numberFlag() *string {
	return f.set.String("repo", os.Getenv("TADA_REPOSITORY"), "with the number of an item: its repository as `owner/name`. Otherwise TADA_REPOSITORY, or the remote origin of this checkout")
}

// itemByNumber returns the long id of an item. Without a repository, that of the
// checkout counts.
func itemByNumber(ctx context.Context, repository, number string) (string, error) {
	if repository == "" {
		if repository = originRepository(); repository == "" {
			return "", fmt.Errorf("in which repository is %s? Use --repo <owner/name> before the number, set TADA_REPOSITORY, or work in a checkout with a remote origin. Nothing was started", oneLine(number))
		}
	}
	client, address, option, err := connection()
	if err != nil {
		return "", err
	}
	answer, err := tadav1connect.NewBacklogServiceClient(client, address, option).
		GetItem(ctx, connect.NewRequest(&tadav1.GetItemRequest{Repository: repository, Number: number}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return "", fmt.Errorf("%s: %s in %s. Nothing was started. tada item list --repo <owner/name> shows the numbers of a repository", message(err), oneLine(number), oneLine(repository))
	}
	if err != nil {
		return "", err
	}
	return answer.Msg.Details.Item.Id, nil
}

// startPlan lets an agent turn a specification into drafts, and follows it. The
// specification is an item, or a file that becomes one.
func startPlan(ctx context.Context, args []string) error {
	f := newRunFlags("plan", true)
	repository := f.numberFlag()
	if err := f.set.Parse(args); err != nil {
		return helped(err)
	}
	f.settings.Pipeline = "planner"
	client, control, err := runs()
	if err != nil {
		return err
	}
	var item string
	switch f.set.NArg() {
	case 1:
		if item, err = itemByNumber(ctx, *repository, f.set.Arg(0)); err != nil {
			return err
		}
	case 2:
		if item, err = createItem(ctx, client, f.set.Arg(0), f.set.Arg(1), *f.source); err != nil {
			return err
		}
	default:
		return errors.New("want the number of an item, or a repository and a file with the specification (- for the standard input)")
	}
	return begin(ctx, client, control, item, f)
}

// startRework lets an agent change a plan that nobody has approved. The number is
// that of its epic or of its specification.
func startRework(ctx context.Context, args []string) error {
	f := newRunFlags("rework", false)
	repository := f.set.String("repo", os.Getenv("TADA_REPOSITORY"), "the repository as `owner/name`. Otherwise TADA_REPOSITORY, or the remote origin of this checkout")
	text := f.set.String("request", "", "what the agent should change, as a `text` instead of a file")
	specification := f.set.String("specification", "", "a `file` with a new text for the specification. It replaces the old one, and its first line is the title. Then a request is not needed")
	if err := f.set.Parse(args); err != nil {
		return helped(err)
	}
	f.settings.Pipeline = "rework"
	f.request = strings.TrimSpace(*text)
	switch {
	case f.set.NArg() == 2 && f.request == "":
		in := io.Reader(os.Stdin)
		if f.set.Arg(1) != "-" {
			file, err := os.Open(f.set.Arg(1))
			if err != nil {
				return err
			}
			defer func() { _ = file.Close() }()
			in = file
		}
		read, err := readText(in)
		if err != nil {
			return err
		}
		if f.request = strings.TrimSpace(read); f.request == "" {
			return errors.New("the request is empty")
		}
	case f.set.NArg() != 1:
		return errors.New("want the number of a plan or of its specification, and the request: as a file (- for the standard input), or as --request <text>")
	}
	if *repository == "" {
		*repository = originRepository()
	}
	connected, address, option, err := connection()
	if err != nil {
		return err
	}
	items := tadav1connect.NewBacklogServiceClient(connected, address, option)
	answer, err := tadav1connect.NewPlanServiceClient(connected, address, option).
		GetPlan(ctx, connect.NewRequest(&tadav1.GetPlanRequest{Repository: *repository, Number: f.set.Arg(0)}))
	if err != nil {
		return err
	}
	plan := answer.Msg.Plan
	item, err := items.GetItem(ctx, connect.NewRequest(&tadav1.GetItemRequest{Repository: *repository, Number: plan.Specification}))
	if err != nil {
		return err
	}
	if *specification != "" {
		if plan.ApprovedAt != nil {
			return fmt.Errorf("the plan %s is approved, so no agent changes it any more. Nothing was changed", oneLine(plan.Number))
		}
		title, body, err := readItem(*specification)
		if err != nil {
			return err
		}
		if title == "" || body == "" {
			return errors.New("a specification needs a title in its first line, and a text below it")
		}
		_, err = items.EditItems(ctx, connect.NewRequest(&tadav1.EditItemsRequest{
			Repository: *repository, Change: &tadav1.ItemChange{Title: &title, Description: &body},
			Items: []*tadav1.ItemVersion{{Number: plan.Specification, Version: item.Msg.Details.Item.Version}},
		}))
		if err != nil {
			return err
		}
		say("%s has the new text", oneLine(plan.Specification))
	}
	client, control, err := runs()
	if err != nil {
		return err
	}
	return begin(ctx, client, control, item.Msg.Details.Item.Id, f)
}

func createItem(ctx context.Context, client tadav1connect.RunServiceClient, repository, file, source string) (string, error) {
	title, body, err := readItem(file)
	if err != nil {
		return "", err
	}
	item, err := client.CreateWorkItem(ctx, connect.NewRequest(&tadav1.CreateWorkItemRequest{
		Repository: repository, Title: title, Body: body, SourceUrl: source,
	}))
	if err != nil {
		return "", err
	}
	warnHidden(item.Msg.HiddenText, "text")
	return item.Msg.WorkItemId, nil
}

func warnHidden(hidden *tadav1.HiddenText, what string) {
	if hidden.GetCharacters() > 0 {
		_, _ = fmt.Fprintf(stderr, "Careful: the %s has %d characters that cannot be seen (%s). The agent does not get them.\n",
			what, hidden.Characters, oneLine(strings.Join(hidden.CodePoints, ", ")))
	}
}

func begin(ctx context.Context, client tadav1connect.RunServiceClient, control tadav1connect.ControlServiceClient, item string, f *runFlags) error {
	started, err := client.StartRun(ctx, connect.NewRequest(&tadav1.StartRunRequest{WorkItemId: item, Settings: f.settings, Request: f.request, Mode: f.mode, WorkType: f.work, Review: f.review}))
	if err != nil && f.tellItem {
		return fmt.Errorf("the run on %s did not start: %s", oneLine(f.set.Arg(0)), message(err))
	}
	if err != nil {
		return fmt.Errorf("work item %s is stored, but the run did not start: %s", item, message(err))
	}
	if f.request != "" {
		warnHidden(started.Msg.HiddenText, "request, the specification or the plan")
	}
	if f.tellItem {
		if run, err := client.GetRun(ctx, connect.NewRequest(&tadav1.GetRunRequest{RunId: started.Msg.RunId})); err != nil {
			say("the run has started, but its item cannot be shown: %s", message(err))
		} else {
			say("%s in %s: %s", oneLine(run.Msg.Item), oneLine(run.Msg.Repository), oneLine(run.Msg.Title))
		}
	}
	say("run %s", started.Msg.RunId)
	for _, role := range slices.Sorted(maps.Keys(started.Msg.Models)) {
		say("model of the %s: %s", oneLine(role), oneLine(started.Msg.Models[role]))
	}
	if *f.detach {
		say("to follow it: tada follow %s", started.Msg.RunId)
		return nil
	}
	return follow(ctx, client, control, started.Msg.RunId)
}

func readItem(file string) (title, body string, err error) {
	in := io.Reader(os.Stdin)
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return "", "", err
		}
		defer func() { _ = f.Close() }()
		in = f
	}
	text, err := readText(in)
	if err != nil {
		return "", "", err
	}
	title, body, _ = strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(strings.TrimLeft(title, "# ")), strings.TrimSpace(body), nil
}

func readText(in io.Reader) (string, error) {
	text, err := io.ReadAll(io.LimitReader(in, 1<<20))
	return string(text), err
}

func followRun(ctx context.Context, args []string) error {
	client, control, err := runs()
	if err != nil {
		return err
	}
	return follow(ctx, client, control, args[0])
}

// follow prints what changes in a run until it ends or waits for a person, and
// then what became of it, or what it waits for. Ctrl-C ends only the following.
func follow(ctx context.Context, runs tadav1connect.RunServiceClient, control tadav1connect.ControlServiceClient, id string) error {
	seen, failures, waits, begun := map[string]string{}, 0, "", time.Now()
	for {
		answer, err := runs.GetRun(ctx, connect.NewRequest(&tadav1.GetRunRequest{RunId: id}))
		switch {
		case ctx.Err() != nil:
			return fmt.Errorf("the run %s goes on; tada follow %s follows it again", id, id)
		case err != nil:
			if failures++; failures > 10 || connect.CodeOf(err) != connect.CodeUnavailable {
				return fmt.Errorf("the run goes on, but its state is unknown: %s", message(err))
			}
		default:
			failures = 0
			run := answer.Msg
			for _, step := range run.Steps {
				for _, line := range news(step, seen) {
					say("%s  %s", time.Now().Format(time.TimeOnly), line)
				}
			}
			if p := run.Pause; p != nil && seen["pause"] == "" {
				seen["pause"] = "wanted"
				what := "wants the run to pause"
				if p.Takeover {
					what = "takes the run over"
				}
				say("%s  %s %s. It stops as soon as its work is safe", time.Now().Format(time.TimeOnly), oneLine(p.AskedBy), what)
			}
			switch run.Status {
			case "queued":
				if time.Since(begun) < 3*time.Second {
					break // most runs begin at once
				}
				if reason := waitsFor(ctx, control, id); reason != "" && reason != waits {
					waits = reason
					say("%s  the run waits: %s", time.Now().Format(time.TimeOnly), oneLine(reason))
				}
			case "waiting":
				if run.Wait == nil {
					break // somebody has just answered
				}
				say("")
				printWait(stdout, id, run.Wait)
				return nil
			case "succeeded", "failed", "stopped":
				say("")
				printRun(stdout, id, run)
				if run.Status != "succeeded" {
					return fmt.Errorf("the run %s; a person must look at the work item", run.Status)
				}
				return nil
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

// news returns a line for each thing about a step that the person has not
// seen yet, and remembers it.
func news(step *tadav1.Step, seen map[string]string) []string {
	var lines []string
	tell := func(key, value, line string) {
		if key = step.Id + " " + key; seen[key] != value {
			seen[key] = value
			lines = append(lines, line)
		}
	}
	title := fmt.Sprintf("%s %d", oneLine(step.Name), step.Attempt)
	status := title + ": " + oneLine(step.Status)
	if step.EndReason != "" {
		status += ": " + oneLine(step.EndReason)
	}
	tell("status", step.Status, status)
	if a := step.Agent; a != nil {
		// Each ten events, so that a busy agent does not fill the screen.
		if a.Events > 0 && step.Status == "running" {
			tell("events", fmt.Sprint(a.Events/10), fmt.Sprintf("%s: the agent works: %d events, %s so far", title, a.Events, euro(step.CostMicroeuro)))
		}
		if a.InterruptRequested {
			tell("interrupt", "yes", title+": the agent is told to stop")
		}
		if a.Messages > 0 {
			read := a.Messages - a.UndeliveredMessages
			tell("messages", fmt.Sprint(a.Messages, read), fmt.Sprintf("%s: the agent has got %d of %d messages", title, read, a.Messages))
		}
	}
	for _, g := range step.Gates {
		tell("gate "+g.Gate+" "+g.TreeHash, g.Outcome, fmt.Sprintf("%s: gate %s %s: %s", title, oneLine(g.Gate), oneLine(g.Outcome), oneLine(g.Summary)))
	}
	return lines
}

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// startRun makes a work item from a file, starts a run on it and follows it
// until it ends. The text that the person sees in the file is what they accept.
func startRun(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("tada run", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	settings := &tadav1.RunSettings{}
	flags.StringVar(&settings.Executor, "executor", "openhands", "the agent; fake:<script> in a development environment")
	flags.StringVar(&settings.Model, "model", "", "the model, required")
	flags.StringVar(&settings.GatewayMode, "mode", "live", "live, record, fake or replay")
	flags.StringVar(&settings.FakeScript, "script", "", "the script that answers instead of a model, for the mode fake")
	flags.StringVar(&settings.RecordedRunId, "recorded-run", "", "the run whose recording answers, for the mode replay")
	source := flags.String("source", "", "the address of the issue that the text is from")
	detach := flags.Bool("detach", false, "do not wait for the end")
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	if flags.NArg() != 2 {
		return errors.New("want a repository and a file with the text (- for the standard input)")
	}
	title, body, err := readItem(flags.Arg(1))
	if err != nil {
		return err
	}
	client, address, option, err := connection()
	if err != nil {
		return err
	}
	runs := tadav1connect.NewRunServiceClient(client, address, option)
	item, err := runs.CreateWorkItem(ctx, connect.NewRequest(&tadav1.CreateWorkItemRequest{
		Repository: flags.Arg(0), Title: title, Body: body, SourceUrl: *source,
	}))
	if err != nil {
		return err
	}
	if hidden := item.Msg.HiddenText; hidden.GetCharacters() > 0 {
		fmt.Fprintf(os.Stderr, "Careful: the text has %d characters that cannot be seen (%s). The agent does not get them.\n",
			hidden.Characters, strings.Join(hidden.CodePoints, ", "))
	}
	started, err := runs.StartRun(ctx, connect.NewRequest(&tadav1.StartRunRequest{WorkItemId: item.Msg.WorkItemId, Settings: settings}))
	if err != nil {
		return fmt.Errorf("work item %s is stored, but the run did not start: %s", item.Msg.WorkItemId, message(err))
	}
	fmt.Println("run", started.Msg.RunId)
	if *detach {
		return nil
	}
	return follow(ctx, runs, tadav1connect.NewControlServiceClient(client, address, option), started.Msg.RunId)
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
	text, err := io.ReadAll(io.LimitReader(in, 1<<20))
	if err != nil {
		return "", "", err
	}
	title, body, _ = strings.Cut(strings.TrimSpace(string(text)), "\n")
	return strings.TrimSpace(strings.TrimLeft(title, "# ")), strings.TrimSpace(body), nil
}

// follow prints each change of a step, and the end.
func follow(ctx context.Context, runs tadav1connect.RunServiceClient, control tadav1connect.ControlServiceClient, id string) error {
	seen, failures, waits, begun := map[string]string{}, 0, "", time.Now()
	for {
		answer, err := runs.GetRun(ctx, connect.NewRequest(&tadav1.GetRunRequest{RunId: id}))
		if err != nil {
			if failures++; failures > 10 || ctx.Err() != nil || connect.CodeOf(err) != connect.CodeUnavailable {
				return fmt.Errorf("the run goes on, but its state is unknown: %s", message(err))
			}
		} else {
			failures = 0
			run := answer.Msg
			for _, step := range run.Steps {
				if seen[step.Id] == step.Status {
					continue
				}
				seen[step.Id] = step.Status
				line := fmt.Sprintf("%s  %s %d: %s", time.Now().Format(time.TimeOnly), step.Name, step.Attempt, step.Status)
				if step.EndReason != "" {
					line += ": " + visible(step.EndReason)
				}
				fmt.Println(line)
			}
			switch run.Status {
			case "queued":
				if time.Since(begun) < 3*time.Second {
					break // most runs begin at once
				}
				if reason := waitsFor(ctx, control, id); reason != "" && reason != waits {
					waits = reason
					fmt.Printf("%s  the run waits: %s\n", time.Now().Format(time.TimeOnly), visible(reason))
				}
			case "succeeded":
				fmt.Printf("in staging: commit %s, tree %s, for %.4f EUR\n", run.StagingCommit, run.StagingTree, float64(run.CostMicroeuro)/1e6)
				fmt.Printf("an approver decides now: tada review %s\n", id)
				return nil
			case "failed", "stopped":
				return fmt.Errorf("the run %s; a person must look at the work item: %s", run.Status, visible(run.EndReason))
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the run %s goes on", id)
		case <-time.After(time.Second):
		}
	}
}

// visible keeps a text from a sandbox from controlling the terminal.
func visible(text string) string {
	return strings.Map(func(c rune) rune {
		if c != '\n' && c != '\t' && (unicode.IsControl(c) || unicode.Is(unicode.Cf, c)) {
			return -1
		}
		return c
	}, text)
}

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// sendMessage gives the agent of a run a message: the words after the id, or
// the standard input after -.
func sendMessage(ctx context.Context, args []string) error {
	text, err := wordsOrInput(args[1:])
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("what should the agent know?")
	}
	client, _, err := runs()
	if err != nil {
		return err
	}
	answer, err := client.SendMessage(ctx, connect.NewRequest(&tadav1.SendMessageRequest{RunId: args[0], Text: text}))
	if err != nil {
		return err
	}
	warnHidden(answer.Msg.HiddenText, "message")
	say("the agent of the step %s gets it before its next step; tada follow %s shows when", answer.Msg.StepId, args[0])
	say("You have steered this run now, so somebody else must approve its change if there is somebody")
	return nil
}

// interrupt stops the agent of a run and keeps what it changed. tada stop run
// ends the whole run at once instead.
func interrupt(ctx context.Context, args []string) error {
	client, _, err := runs()
	if err != nil {
		return err
	}
	answer, err := client.InterruptRun(ctx, connect.NewRequest(&tadav1.InterruptRunRequest{RunId: args[0], Reason: strings.Join(args[1:], " ")}))
	if err != nil {
		return err
	}
	say("the agent of the step %s is told to stop. What it changed is kept, and the work item goes to a person", answer.Msg.StepId)
	say("If it does not stop within a few minutes, tada ends it. tada follow %s shows the end", args[0])
	return nil
}

// wordsOrInput joins the words of a text, or reads it from the standard input
// after -.
func wordsOrInput(args []string) (string, error) {
	text := strings.Join(args, " ")
	if text != "-" {
		return text, nil
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10+1))
	return string(data), err
}

// pauseRun asks for a pause of one run. tada stop repository pauses a whole
// repository, and ends its runs.
func pauseRun(ctx context.Context, args []string) error {
	client, _, err := runs()
	if err != nil {
		return err
	}
	if _, err := client.PauseRun(ctx, connect.NewRequest(&tadav1.PauseRunRequest{RunId: args[0], Reason: strings.Join(args[1:], " ")})); err != nil {
		return err
	}
	say("the run stops as soon as its work is safe: an agent at once, gates and a reviewer after their step. Then it holds no sandbox")
	say("tada follow %s shows when. To let it go on: tada resume run %s [message for the agent]", args[0], args[0])
	return nil
}

// resumeRun lets a paused run go on, with a message for its next agent if there
// are words after the id.
func resumeRun(ctx context.Context, args []string) error {
	text, err := wordsOrInput(args[1:])
	if err != nil {
		return err
	}
	client, _, err := runs()
	if err != nil {
		return err
	}
	answer, err := client.ResumeRun(ctx, connect.NewRequest(&tadav1.ResumeRunRequest{RunId: args[0], Message: text}))
	if err != nil {
		return err
	}
	warnHidden(answer.Msg.HiddenText, "message")
	if answer.Msg.TakenBack {
		say("the pause was not in effect yet, and is taken back: the run just goes on")
		return nil
	}
	say("the run goes on as soon as it has a place; tada follow %s follows it", args[0])
	if strings.TrimSpace(text) != "" {
		say("You have steered this run now, so somebody else must approve its change if there is somebody")
	}
	return nil
}

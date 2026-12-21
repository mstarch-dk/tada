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
	text := strings.Join(args[1:], " ")
	if text == "-" {
		data, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10+1))
		if err != nil {
			return err
		}
		text = string(data)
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

package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// showTranscript prints what agents have written, so nothing of it reaches the
// terminal without revealed.
func showTranscript(ctx context.Context, args []string) error {
	client, address, option, err := connection()
	if err != nil {
		return err
	}
	answer, err := tadav1connect.NewTranscriptServiceClient(client, address, option).
		GetTranscript(ctx, connect.NewRequest(&tadav1.GetTranscriptRequest{RunId: args[0]}))
	if err != nil {
		return err
	}
	var step string
	for _, e := range answer.Msg.Events {
		if name := fmt.Sprintf("%s %d", e.Step, e.Attempt); name != step {
			step = name
			fmt.Printf("\n== %s\n", step)
		}
		what := strings.TrimSpace(e.Type + " " + e.Tool)
		if e.Failed {
			what += " (failed)"
		}
		fmt.Printf("%s  %s\n%s\n", e.OccurredAt.AsTime().Local().Format(time.TimeOnly), revealed(what), indent(revealed(e.Text)))
	}
	if len(answer.Msg.Events) == 0 {
		fmt.Println("no agent has said anything in this run")
	}
	if answer.Msg.Cut {
		fmt.Printf("\nThere is more. These are the first %d events.\n", len(answer.Msg.Events))
	}
	return nil
}

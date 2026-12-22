package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

func toolService() (tadav1connect.ToolServiceClient, error) {
	client, address, option, err := connection()
	if err != nil {
		return nil, err
	}
	return tadav1connect.NewToolServiceClient(client, address, option), nil
}

// tools lists the tools of the MCP servers.
func tools(ctx context.Context, _ []string) error {
	c, err := toolService()
	if err != nil {
		return err
	}
	answer, err := c.ListTools(ctx, connect.NewRequest(&tadav1.ListToolsRequest{}))
	if err != nil {
		return err
	}
	printTools(stdout, answer.Msg.Tools)
	return nil
}

func printTools(to io.Writer, tools []*tadav1.Tool) {
	if len(tools) == 0 {
		_, _ = fmt.Fprintln(to, "There are no tools.")
	}
	for _, t := range tools {
		_, _ = fmt.Fprintf(to, "%-12s %s\n", toolState(t), oneLine(t.Server+"/"+t.Name))
	}
}

// toolState says whether a run can use a tool, and if not, why.
func toolState(t *tadav1.Tool) string {
	switch {
	case t.Offered == nil:
		return "gone"
	case t.Approved == nil:
		return "not approved"
	case t.Approved.Sha256 != t.Offered.Sha256:
		return "CHANGED"
	}
	return "approved"
}

// showTool shows everything that an agent would see of a tool.
func showTool(ctx context.Context, args []string) error {
	c, err := toolService()
	if err != nil {
		return err
	}
	answer, err := c.ListTools(ctx, connect.NewRequest(&tadav1.ListToolsRequest{}))
	if err != nil {
		return err
	}
	for _, t := range answer.Msg.Tools {
		if t.Server+"/"+t.Name == args[0] {
			printTool(stdout, t)
			return nil
		}
	}
	return fmt.Errorf("there is no tool %q", args[0])
}

func printTool(to io.Writer, t *tadav1.Tool) {
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(to, format+"\n", args...) }
	line("%s: %s", oneLine(t.Server+"/"+t.Name), toolState(t))
	if t.Approved != nil {
		line("approved by %s on %s", oneLine(t.ApprovedBy), t.ApprovedAt.AsTime().Local().Format(time.DateTime))
		if t.Offered == nil || t.Offered.Sha256 != t.Approved.Sha256 {
			line("\nApproved, sha256 %s:\n%s", oneLine(t.Approved.Sha256), indent(definitionText(t.Approved.Json)))
		}
	}
	if t.Offered == nil {
		line("\nThe server does not have it since %s.", t.OfferedSince.AsTime().Local().Format(time.DateTime))
		return
	}
	line("\nThe server offers this since %s. Whoever runs the server wrote it:\n%s", t.OfferedSince.AsTime().Local().Format(time.DateTime), indent(definitionText(t.Offered.Json)))
	if toolState(t) != "approved" {
		line("\nTo let runs use exactly this, if the definition of their agent allows it:\n  tada tools approve %s %s", oneLine(t.Server+"/"+t.Name), oneLine(t.Offered.Sha256))
	}
}

// definitionText puts each field on a line. JSON has escapes for some characters
// that a person does not see, so those are shown too.
func definitionText(data string) string {
	var out bytes.Buffer
	if err := json.Indent(&out, []byte(data), "", "  "); err != nil {
		return revealed(data)
	}
	return revealed(out.String())
}

func approveTool(ctx context.Context, args []string) error {
	server, name, err := splitTool(args[0])
	if err != nil {
		return err
	}
	c, err := toolService()
	if err != nil {
		return err
	}
	if _, err := c.ApproveTool(ctx, connect.NewRequest(&tadav1.ApproveToolRequest{Server: server, Name: name, Sha256: args[1]})); err != nil {
		return err
	}
	printLine("Approved. The agents whose definition names", oneLine(args[0]), "can use it from now on.")
	return nil
}

func blockTool(ctx context.Context, args []string) error {
	server, name, err := splitTool(args[0])
	if err != nil {
		return err
	}
	c, err := toolService()
	if err != nil {
		return err
	}
	if _, err := c.BlockTool(ctx, connect.NewRequest(&tadav1.BlockToolRequest{Server: server, Name: name, Reason: strings.Join(args[1:], " ")})); err != nil {
		return err
	}
	printLine("Blocked. No run can use", oneLine(args[0]), "from the next call on.")
	return nil
}

func splitTool(s string) (server, name string, err error) {
	server, name, ok := strings.Cut(s, "/")
	if !ok {
		return "", "", errors.New("write the tool as <server>/<tool>, as tada tools shows it")
	}
	return server, name, nil
}

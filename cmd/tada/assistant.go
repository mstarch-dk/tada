package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// assistantCommands are for the tokens of assistants (ADR-0038), and for the
// assistants themselves. docs/assistants.md says who runs which.
var assistantCommands = []command{
	{"assistant token", "<name>", "make a token for an assistant, such as Claude Code, and print it once. Not on the account where the assistant works", 1, newAssistant},
	{"assistant list", "", "list your assistants whose token has not ended", 0, listAssistants},
	{"assistant end", "<name>", "end the token of an assistant, from its next request on", 1, endAssistant},
	{"mcp", "[--repo <owner/name>]", "serve the backlog to an assistant as an MCP server on the standard input and output. Needs the token of an assistant", ownHelp, serveBacklog},
}

func isAssistantToken(token string) bool { return strings.HasPrefix(token, auth.AssistantPrefix) }

// storeAssistant is tada login --assistant: from then on, every command here is
// one of the assistant.
func storeAssistant(ctx context.Context, from io.Reader) error {
	_, _ = fmt.Fprintln(stderr, "Paste the token of the assistant:")
	line, err := bufio.NewReader(io.LimitReader(from, 1024)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	token := strings.TrimSpace(line)
	if !isAssistantToken(token) {
		return fmt.Errorf("this is not the token of an assistant, which begins with %s. The person makes one on the page Assistants, or with tada assistant token", auth.AssistantPrefix)
	}
	tokens, err := readSessions()
	if err != nil {
		return err
	}
	if before := tokens[apiURL()]; before != "" && !isAssistantToken(before) {
		return errors.New("this account has the session of a person, which would go on without being here. End it first: tada logout")
	}
	if err := saveSession(token); err != nil {
		return err
	}
	return whoami(ctx, nil)
}

// noAssistantHere refuses to put the session of a person where an assistant
// works, which could then use it.
func noAssistantHere() error {
	tokens, err := readSessions()
	if err != nil {
		return err
	}
	if isAssistantToken(tokens[apiURL()]) {
		return errors.New("an assistant works on this account, and could use your session. Log in on the pages or with another account; or, if no assistant works here any more, end its token first: tada logout")
	}
	return nil
}

func assistantClient() (tadav1connect.AssistantServiceClient, error) {
	httpClient, url, session, err := connection()
	if err != nil {
		return nil, err
	}
	return tadav1connect.NewAssistantServiceClient(httpClient, url, session), nil
}

func newAssistant(ctx context.Context, args []string) error {
	client, err := assistantClient()
	if err != nil {
		return err
	}
	made, err := client.CreateAssistantToken(ctx, connect.NewRequest(&tadav1.CreateAssistantTokenRequest{Name: strings.Join(args, " ")}))
	if err != nil {
		return err
	}
	// The token alone on the standard output, for a pipe.
	_, _ = fmt.Fprintf(stderr, "The token of %s, shown only now. It ends at %s, or at %s if it is not used before.\nWhere the assistant works: tada login --assistant\n",
		oneLine(made.Msg.Assistant.Name), minute(made.Msg.Assistant.EndsAt), minute(made.Msg.Assistant.EndsUnusedAt))
	printLine(made.Msg.Token)
	return nil
}

func listAssistants(ctx context.Context, _ []string) error {
	client, err := assistantClient()
	if err != nil {
		return err
	}
	list, err := client.ListAssistantTokens(ctx, connect.NewRequest(&tadav1.ListAssistantTokensRequest{}))
	if err != nil {
		return err
	}
	if len(list.Msg.Assistants) == 0 {
		say("You have no assistant")
	}
	table := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	for _, a := range list.Msg.Assistants {
		_, _ = fmt.Fprintf(table, "%s\tlast used %s\tends at %s\tor, if not used before, at %s\n", oneLine(a.Name), minute(a.LastUsedAt), minute(a.EndsAt), minute(a.EndsUnusedAt))
	}
	return table.Flush()
}

func endAssistant(ctx context.Context, args []string) error {
	client, err := assistantClient()
	if err != nil {
		return err
	}
	list, err := client.ListAssistantTokens(ctx, connect.NewRequest(&tadav1.ListAssistantTokensRequest{}))
	if err != nil {
		return err
	}
	name := strings.Join(args, " ")
	i := slices.IndexFunc(list.Msg.Assistants, func(a *tadav1.AssistantToken) bool { return a.Name == name })
	if i < 0 {
		return fmt.Errorf("you have no assistant %q, or its token has ended already; tada assistant list shows them", name)
	}
	_, err = client.EndAssistantToken(ctx, connect.NewRequest(&tadav1.EndAssistantTokenRequest{Id: list.Msg.Assistants[i].Id}))
	return err
}

// serveBacklog is tada mcp.
func serveBacklog(ctx context.Context, args []string) error {
	f := newBacklogFlags("mcp", "[--repo <owner/name>]")
	if _, err := f.open(args, 0, 0); err != nil {
		return helped(err)
	}
	return mcpServer{repository: f.repository}.serve(ctx, os.Stdin)
}

func minute(t *timestamppb.Timestamp) string { return t.AsTime().Local().Format("2006-01-02 15:04") }

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

func repositoryService() (tadav1connect.RepositoryServiceClient, error) {
	client, address, option, err := connection()
	if err != nil {
		return nil, err
	}
	return tadav1connect.NewRepositoryServiceClient(client, address, option), nil
}

func listRepositories(ctx context.Context, args []string) error {
	if len(args) > 0 {
		return errors.New("want tada repositories, tada repositories add or tada repositories level")
	}
	c, err := repositoryService()
	if err != nil {
		return err
	}
	answer, err := c.ListRepositories(ctx, connect.NewRequest(&tadav1.ListRepositoriesRequest{}))
	if err != nil {
		return err
	}
	for _, r := range answer.Msg.Repositories {
		printRepository(stdout, r)
	}
	if len(answer.Msg.Repositories) == 0 {
		printLine("tada knows no repository yet.")
	}
	return nil
}

func printRepository(to io.Writer, r *tadav1.Repository) {
	line := liner(to)
	line("%-9s %s (on GitHub: %s)", oneLine(r.DataLevel), oneLine(r.Name), oneLine(r.Product))
	line("          %s", maySee(r))
	if r.SetAt == nil {
		line("          nobody has set the level yet")
		return
	}
	line("          set by %s on %s: %s", oneLine(r.SetBy), r.SetAt.AsTime().Local().Format(time.DateTime), oneLine(r.Reason))
}

func maySee(r *tadav1.Repository) string {
	if len(r.Providers) == 0 {
		return "no model provider may see its code"
	}
	return "these model providers may see its code: " + oneLine(strings.Join(r.Providers, ", "))
}

func addRepository(ctx context.Context, args []string) error {
	if len(args) != 2 {
		return errors.New("want two names, that in Forgejo and that on GitHub")
	}
	c, err := repositoryService()
	if err != nil {
		return err
	}
	answer, err := c.AddRepository(ctx, connect.NewRequest(&tadav1.AddRepositoryRequest{Name: args[0], Product: args[1]}))
	if err != nil {
		return err
	}
	printLine("Added.")
	printRepository(stdout, answer.Msg.Repository)
	return nil
}

func setDataLevel(ctx context.Context, args []string) error {
	c, err := repositoryService()
	if err != nil {
		return err
	}
	answer, err := c.SetDataLevel(ctx, connect.NewRequest(&tadav1.SetDataLevelRequest{Repository: args[0], DataLevel: args[1], Reason: strings.Join(args[2:], " ")}))
	if err != nil {
		return err
	}
	printLine(fmt.Sprintf("The data level was %s and is now %s, from the next call of a model on.", oneLine(answer.Msg.Before), oneLine(answer.Msg.Repository.DataLevel)))
	printRepository(stdout, answer.Msg.Repository)
	return nil
}

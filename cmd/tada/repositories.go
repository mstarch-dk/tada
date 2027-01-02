package main

import (
	"context"
	"errors"
	"flag"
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
		return errors.New("want tada repositories, tada repositories add, tada repositories checks, tada repositories level or tada repositories real-model")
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
		printRealModel(stdout, r)
	}
	if len(answer.Msg.Repositories) == 0 {
		printLine("tada knows no repository yet.")
	}
	return nil
}

func printRepository(to io.Writer, r *tadav1.Repository) {
	line := liner(to)
	other := ""
	if r.Name != r.Product {
		other = ": " + oneLine(r.Product)
	}
	line("%-9s %s (on %s%s)", oneLine(r.DataLevel), oneLine(r.Name), oneLine(r.Host), other)
	line("          %s", maySee(r))
	if r.SetAt == nil {
		line("          nobody has set the level yet")
		return
	}
	line("          set by %s on %s: %s", oneLine(r.SetBy), r.SetAt.AsTime().Local().Format(time.DateTime), oneLine(r.Reason))
}

func printRealModel(to io.Writer, r *tadav1.Repository) {
	line, may := liner(to), "may not"
	if r.RealModel {
		may = "may"
	}
	line("          a real model %s work in the general pipeline", may)
	if r.RealModelSetAt != nil {
		line("          decided by %s on %s: %s", oneLine(r.RealModelSetBy), r.RealModelSetAt.AsTime().Local().Format(time.DateTime), oneLine(r.RealModelReason))
	}
}

func maySee(r *tadav1.Repository) string {
	if len(r.Providers) == 0 {
		return "no model provider may see its code"
	}
	return "these model providers may see its code: " + oneLine(strings.Join(r.Providers, ", "))
}

func addRepository(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("tada repositories add", flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() {
		_, _ = fmt.Fprint(stderr, "usage: tada repositories add [--host <name>] [--forgejo <owner/name>] <owner/name on the product host>\n\n")
		f.PrintDefaults()
	}
	req := &tadav1.AddRepositoryRequest{}
	f.StringVar(&req.Name, "forgejo", "", "the name of its copy in Forgejo, as owner/name, if that is not the one on the product host")
	f.StringVar(&req.Host, "host", "", "the product host, by its name in the configuration of tada, if there are several")
	if err := f.Parse(args); err != nil {
		return helped(err)
	}
	if f.NArg() != 1 {
		f.Usage()
		return errors.New("which repository on the product host?")
	}
	req.Product = f.Arg(0)
	c, err := repositoryService()
	if err != nil {
		return err
	}
	answer, err := c.AddRepository(ctx, connect.NewRequest(req))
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

func setRealModel(ctx context.Context, args []string) error {
	if args[1] != "allow" && args[1] != "refuse" {
		return fmt.Errorf("want allow or refuse, and not %q", args[1])
	}
	c, err := repositoryService()
	if err != nil {
		return err
	}
	answer, err := c.SetRealModel(ctx, connect.NewRequest(&tadav1.SetRealModelRequest{Repository: args[0], Allowed: args[1] == "allow", Reason: strings.Join(args[2:], " ")}))
	if err != nil {
		return err
	}
	m := answer.Msg
	now := "is refused"
	if m.Allowed {
		now = "is allowed"
	}
	if m.Before == m.Allowed {
		now += ", as before"
	}
	printLine(fmt.Sprintf("A real model in the general pipeline %s in %s, from the next run on.", now, oneLine(args[0])))
	switch {
	case m.Allowed && m.DataLevel == "none":
		printLine("The data level is still none, so no run with a real model begins: tada repositories level")
	case !m.Allowed && m.Before:
		printLine("Runs that were started before go on. To end them: tada stop repository. To cut off every model at once: tada repositories level <owner/name> none <reason>")
	}
	return nil
}

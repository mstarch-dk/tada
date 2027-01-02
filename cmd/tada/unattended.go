package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// unattended shows every repository, also those without the permission.
func unattended(ctx context.Context, args []string) error {
	if len(args) > 0 {
		return errors.New("want tada unattended, tada unattended allow or tada unattended end")
	}
	c, err := control()
	if err != nil {
		return err
	}
	answer, err := c.GetStatus(ctx, connect.NewRequest(&tadav1.GetStatusRequest{}))
	if err != nil {
		return err
	}
	for _, u := range answer.Msg.Unattended {
		printUnattended(stdout, u)
	}
	if len(answer.Msg.Unattended) == 0 {
		printLine("tada knows no repository yet.")
	}
	return nil
}

// printUnattended has one line for the state, and one for each thing that a
// person can do about it.
func printUnattended(to io.Writer, u *tadav1.Unattended) {
	line := liner(to)
	name := oneLine(u.Repository)
	// missing has the refusals too, so they come once, at the top.
	missing := slices.DeleteFunc(slices.Clone(u.Missing), func(m string) bool { return slices.Contains(u.Refused, m) })
	if len(u.Refused) > 0 {
		line("REFUSED  %s: tada delivers nothing to the product, also not with an approval", name)
		for _, r := range u.Refused {
			line("           refused: %s", oneLine(r))
		}
	}
	defer func() {
		for _, m := range u.AlsoMissing {
			line("           for information: %s", oneLine(m))
		}
	}()
	if !u.Allowed {
		line("manual   %s: every change needs an approval in tada", name)
		for _, m := range missing {
			line("           missing: %s", oneLine(m))
		}
		if len(u.Missing) == 0 {
			line("           the conditions are met, so the owner can allow it: tada unattended allow")
		}
		return
	}
	by := fmt.Sprintf("allowed by %s on %s: %s", oneLine(u.AllowedBy), u.AllowedAt.AsTime().Local().Format(time.DateTime), oneLine(u.Reason))
	if len(u.Missing) == 0 {
		line("allowed  %s may work without an approval, %s", name, by)
	} else {
		line("MANUAL   %s needs an approval for now, although it was %s", name, by)
	}
	for _, m := range missing {
		line("           missing: %s", oneLine(m))
	}
	if u.OnlyPublicItems {
		line("           agents get only items that are marked as public")
	}
	if u.ReleasedWithoutMark > 0 {
		line("           %d released items wait for that mark: tada item edit --public", u.ReleasedWithoutMark)
	}
}

func allowUnattended(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("tada unattended allow", flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() {
		_, _ = fmt.Fprint(stderr, `usage: tada unattended allow --exceptions-checked --token-checked <owner/name> <reason>

Look at two things on GitHub first, which the app of tada cannot see:

`)
		f.PrintDefaults()
	}
	req := &tadav1.AllowUnattendedRequest{}
	f.BoolVar(&req.ConfirmExceptions, "exceptions-checked", false, "Settings, Rules, Rulesets: in each ruleset for main, only the role of the administrators may skip the rules, and not the app of tada")
	f.BoolVar(&req.ConfirmToken, "token-checked", false, "Settings, Actions, General, Workflow permissions: the token may only read")
	if err := f.Parse(args); err != nil {
		return helped(err)
	}
	if f.NArg() < 2 {
		f.Usage()
		return errors.New("which repository, and why?")
	}
	req.Repository, req.Reason = f.Arg(0), strings.Join(f.Args()[1:], " ")
	c, err := control()
	if err != nil {
		return err
	}
	answer, err := c.AllowUnattended(ctx, connect.NewRequest(req))
	if err != nil {
		return err
	}
	printUnattended(stdout, answer.Msg.Unattended)
	printLine("From now on, the change of a new run in the mode auto or plan goes without an approval. auto is the default of a repository: tada item settings. A run from before waits for you as before.")
	return nil
}

func endUnattended(ctx context.Context, args []string) error {
	c, err := control()
	if err != nil {
		return err
	}
	if _, err := c.EndUnattended(ctx, connect.NewRequest(&tadav1.EndUnattendedRequest{Repository: args[0], Reason: strings.Join(args[1:], " ")})); err != nil {
		return err
	}
	printLine("Every change of this repository needs an approval again, and agents can read every released item.")
	return nil
}

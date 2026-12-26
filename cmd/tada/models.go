package main

import (
	"cmp"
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

func modelService() (tadav1connect.ModelServiceClient, error) {
	client, address, option, err := connection()
	if err != nil {
		return nil, err
	}
	return tadav1connect.NewModelServiceClient(client, address, option), nil
}

// models shows the model of each role.
func models(ctx context.Context, args []string) error {
	if len(args) > 0 {
		return errors.New("want tada models, tada models set or tada models unset")
	}
	c, err := modelService()
	if err != nil {
		return err
	}
	answer, err := c.ListModels(ctx, connect.NewRequest(&tadav1.ListModelsRequest{}))
	if err != nil {
		return err
	}
	printModels(stdout, answer.Msg)
	return nil
}

func printModels(to io.Writer, answer *tadav1.ListModelsResponse) {
	for _, m := range answer.Models {
		var why string
		switch {
		case m.Optional:
			why = "not set, so tada does not ask a model in this role"
		case m.Model == "":
			why = "not set, so each start needs --model"
		case m.FromDefinition:
			why = "from the definition"
		default:
			why = fmt.Sprintf("set by %s on %s", oneLine(cmp.Or(m.SetBy, "an older setting")), m.SetAt.AsTime().Local().Format(time.DateTime))
		}
		_, _ = fmt.Fprintf(to, "%-12s %-20s %s: %s\n", oneLine(m.Role), oneLine(cmp.Or(m.Model, "-")), oneLine(cmp.Or(m.Repository, "everywhere")), why)
	}
	_, _ = fmt.Fprintln(to, "Known models:")
	for _, m := range answer.KnownModels {
		levels := "at the data levels " + strings.Join(m.DataLevels, " and ")
		switch len(m.DataLevels) {
		case 0:
			levels = "not approved yet, so no repository can use it"
		case 1:
			levels = "at the data level " + m.DataLevels[0]
		}
		_, _ = fmt.Fprintf(to, "  %-30s from %s, family %s, %s\n", oneLine(m.Name), oneLine(m.Provider), oneLine(m.Family), oneLine(levels))
	}
}

func setModel(ctx context.Context, args []string) error {
	return changeModel(ctx, args[0], args[1], args[2:])
}

func unsetModel(ctx context.Context, args []string) error {
	return changeModel(ctx, args[0], "", args[1:])
}

func changeModel(ctx context.Context, role, model string, repository []string) error {
	req := &tadav1.SetModelRequest{Role: role, Model: model}
	switch {
	case len(repository) > 1 || len(repository) == 1 && strings.Count(repository[0], "/") != 1:
		return errors.New("want at most one repository, as owner/name")
	case len(repository) == 1:
		req.Repository = repository[0]
	}
	c, err := modelService()
	if err != nil {
		return err
	}
	if _, err := c.SetModel(ctx, connect.NewRequest(req)); err != nil {
		return err
	}
	printLine("Changed. Runs that exist keep their models; this counts from the next one on.")
	return models(ctx, nil)
}

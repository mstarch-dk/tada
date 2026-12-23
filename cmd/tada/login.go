package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// login gets a session and remembers it, or the token of an assistant.
func login(ctx context.Context, args []string) error {
	if len(args) == 1 && args[0] == "--assistant" {
		return storeAssistant(ctx, os.Stdin)
	}
	if err := noAssistantHere(); err != nil {
		return err
	}
	httpClient, url, _, err := connection() // an old session does not matter
	if err != nil {
		return err
	}
	var token string
	switch {
	case len(args) == 0:
		token, err = dexLogin(ctx, tadav1connect.NewLoginServiceClient(httpClient, url))
	case len(args) == 2 && args[0] == "--dev":
		var resp *connect.Response[tadav1.DevLoginResponse]
		resp, err = tadav1connect.NewDevLoginServiceClient(httpClient, url).DevLogin(ctx, connect.NewRequest(&tadav1.DevLoginRequest{User: args[1]}))
		if connect.CodeOf(err) == connect.CodeUnimplemented {
			return errors.New("this server has no development login; use: tada login")
		}
		if err == nil {
			token = resp.Msg.SessionToken
		}
	default:
		return errors.New("usage: tada login [--dev viewer|operator|approver|admin | --assistant]")
	}
	if err != nil {
		return err
	}
	if err := saveSession(token); err != nil {
		return err
	}
	return whoami(ctx, nil)
}

func dexLogin(ctx context.Context, client tadav1connect.LoginServiceClient) (token string, err error) {
	resp, err := client.StartLogin(ctx, connect.NewRequest(&tadav1.StartLoginRequest{}))
	if connect.CodeOf(err) == connect.CodeUnimplemented {
		return "", errors.New("this server has only the development login; use: tada login --dev operator")
	}
	if err != nil {
		return "", err
	}
	start := resp.Msg
	printf("Open this page and log in:\n\n  %s\n\nIt must show the code %s.\n", oneLine(start.VerificationUrl), oneLine(start.UserCode))

	ctx, cancel := context.WithTimeout(ctx, time.Duration(start.ExpiresInSeconds)*time.Second)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "", errors.New("nobody logged in on the page in time; start again")
			}
			return "", errors.New("stopped")
		case <-time.After(time.Duration(start.IntervalSeconds) * time.Second):
		}
		resp, err := client.FinishLogin(ctx, connect.NewRequest(&tadav1.FinishLoginRequest{DeviceCode: start.DeviceCode}))
		if err != nil {
			return "", err
		}
		if !resp.Msg.Pending {
			return resp.Msg.SessionToken, nil
		}
	}
}

func logout(ctx context.Context, _ []string) error {
	httpClient, url, session, err := connection()
	if err != nil {
		return err
	}
	_, err = tadav1connect.NewSessionServiceClient(httpClient, url, session).Logout(ctx, connect.NewRequest(&tadav1.LogoutRequest{}))
	return errors.Join(err, saveSession(""))
}

func whoami(ctx context.Context, _ []string) error {
	httpClient, url, session, err := connection()
	if err != nil {
		return err
	}
	resp, err := tadav1connect.NewSessionServiceClient(httpClient, url, session).GetCaller(ctx, connect.NewRequest(&tadav1.GetCallerRequest{}))
	if err != nil {
		return err
	}
	p := resp.Msg.Person
	if name := resp.Msg.Assistant; name != "" {
		printf("%s, the assistant of %s, who has the roles: %s\nIt can read, and change the backlog as far as these roles allow. Nothing else\n", oneLine(name), oneLine(p.Login), strings.Join(p.Roles, ", "))
		return nil
	}
	printf("%s, with the roles: %s\n", oneLine(p.Login), strings.Join(p.Roles, ", "))
	tellPauses(ctx, tadav1connect.NewControlServiceClient(httpClient, url, session))
	return nil
}

func people(ctx context.Context, _ []string) error {
	httpClient, url, session, err := connection()
	if err != nil {
		return err
	}
	resp, err := tadav1connect.NewPeopleServiceClient(httpClient, url, session).ListPeople(ctx, connect.NewRequest(&tadav1.ListPeopleRequest{}))
	if err != nil {
		return err
	}
	table := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	for _, p := range resp.Msg.People {
		roles := strings.Join(p.Roles, ", ")
		if roles == "" {
			roles = "no role"
		}
		_, _ = fmt.Fprintf(table, "%s\t%s\t%s\n", p.Id, oneLine(p.Login), roles)
	}
	return table.Flush()
}

func grantRole(ctx context.Context, args []string) error {
	httpClient, url, session, err := connection()
	if err != nil {
		return err
	}
	_, err = tadav1connect.NewPeopleServiceClient(httpClient, url, session).GrantRole(ctx,
		connect.NewRequest(&tadav1.GrantRoleRequest{PersonId: args[0], Role: args[1]}))
	return err
}

func revokeRole(ctx context.Context, args []string) error {
	httpClient, url, session, err := connection()
	if err != nil {
		return err
	}
	_, err = tadav1connect.NewPeopleServiceClient(httpClient, url, session).RevokeRole(ctx,
		connect.NewRequest(&tadav1.RevokeRoleRequest{PersonId: args[0], Role: args[1]}))
	return err
}

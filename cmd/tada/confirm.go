package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"connectrpc.com/connect"

	"tada/internal/auth"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

const (
	confirmHeader = auth.ConfirmHeader
	confirmEnv    = "TADA_CONFIRM_SECRET"
)

// question is where a person answers. Only tests set another one.
var question = func() io.Reader {
	// A file or a pipe can be the text of the command, and has no answer.
	if info, err := os.Stdin.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return nil
	}
	return os.Stdin
}

type confirmationKey struct{}

// confirmed does something once more if api finds a secret in it and the person
// wants it stored as it is. Without a terminal, the error says how to repeat the
// command: api accepts the code only for exactly the same request.
func confirmed(ctx context.Context, do func(context.Context) error) error {
	if code := os.Getenv(confirmEnv); code != "" {
		ctx = context.WithValue(ctx, confirmationKey{}, code)
	}
	err := do(ctx)
	about := typedSecrets(err)
	if about == nil || about.Confirmation == "" { // an assistant gets no code
		return err
	}
	if from := question(); from != nil {
		say := func(format string, args ...any) { _, _ = fmt.Fprintf(stderr, format+"\n", args...) }
		say("This seems to have a secret in it:")
		for _, f := range about.Found {
			say("  %s: %s", oneLine(f.Field), oneLine(f.Kind))
		}
		if about.More > 0 {
			say("  and %d more", about.More)
		}
		say("Nothing was stored. If you store it, agents, the providers of their models and everybody who may read it here get it, and it stays in the history.")
		_, _ = fmt.Fprint(stderr, "Store it as it is? Type yes: ")
		switch answer, err := bufio.NewReader(from).ReadString('\n'); {
		case strings.TrimSpace(answer) == "yes":
			return do(context.WithValue(ctx, confirmationKey{}, about.Confirmation))
		case err == nil:
			return errors.New("nothing was stored. Take the secret out, and try again")
		}
	}
	return fmt.Errorf("%s. To confirm it, repeat exactly this command with %s=%s", message(err), confirmEnv, oneLine(about.Confirmation))
}

// typedSecrets returns what api says about secrets in a request, or nil.
func typedSecrets(err error) *tadav1.TypedSecrets {
	refused := new(connect.Error)
	if !errors.As(err, &refused) {
		return nil
	}
	for _, d := range refused.Details() {
		if value, err := d.Value(); err == nil {
			if about, ok := value.(*tadav1.TypedSecrets); ok {
				return about
			}
		}
	}
	return nil
}

// confirming asks about the requests of a client. A stream cannot be sent twice,
// so the command that sends one calls confirmed itself.
type confirming struct{}

func (confirming) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (answer connect.AnyResponse, err error) {
		err = confirmed(ctx, func(ctx context.Context) error {
			if code, ok := ctx.Value(confirmationKey{}).(string); ok {
				req.Header().Set(confirmHeader, code)
			}
			answer, err = next(ctx, req)
			return err
		})
		return answer, err
	}
}

func (confirming) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		conn := next(ctx, spec)
		if code, ok := ctx.Value(confirmationKey{}).(string); ok {
			conn.RequestHeader().Set(confirmHeader, code)
		}
		return conn
	}
}

func (confirming) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

package executor

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/sandbox"
)

// one is a sandbox in which every command ends the same way.
type one struct {
	sandbox.Provider
	code        int
	out, stderr string
	err         error
	after       func()
}

func (o one) Exec(_ context.Context, _ string, c sandbox.Command) (int, error) {
	// As the sandboxes do it, and not in one Write.
	_, _ = io.Copy(c.Stdout, io.MultiReader(strings.NewReader(o.out)))
	_, _ = io.Copy(c.Stderr, io.MultiReader(strings.NewReader(o.stderr)))
	if o.after != nil {
		o.after()
	}
	return o.code, o.err
}

func TestCall(t *testing.T) {
	versions, err := Runner{one{out: `{"git":"2.52"}`}}.Prepare(t.Context(), "x", Source{})
	require.NoError(t, err)
	require.Equal(t, map[string]string{"git": "2.52"}, versions)
	require.NoError(t, Runner{one{out: "not JSON"}}.Call(t.Context(), "x", "stop", nil, nil), "nobody asked for the answer")

	for want, sandbox := range map[string]one{
		"agent-runner prepare: exit code 3: no space left": {code: 3, stderr: "no space left\n"},
		"agent-runner prepare: gone":                       {err: errors.New("gone")},
		"agent-runner prepare: invalid character":          {out: "not JSON"},
		"agent-runner prepare: the answer is too long":     {out: strings.Repeat("x", maxOutput+1)},
		"agent-runner prepare: exit code 1: eeeeeeeee":     {code: 1, stderr: strings.Repeat("e", 1<<20)},
	} {
		_, err := Runner{sandbox}.Prepare(t.Context(), "x", Source{})
		require.ErrorContains(t, err, want)
		require.Less(t, len(err.Error()), 5000)
	}
}

func TestWithPatch(t *testing.T) {
	const whole, part = `{"patch":"ZGlmZg=="}`, `{"patch":"ZGlmZg==","LeftOut":[{}]}`
	finished := Result{Reason: Finished}
	for name, test := range map[string]struct {
		sandbox one
		want    Reason
		detail  string
	}{
		"a whole change":           {one{out: whole}, Finished, ""},
		"a part of a change":       {one{out: part}, Failed, "not complete"},
		"a change that is no JSON": {one{out: "x"}, Failed, "cannot be read"},
		"agent-runner fails":       {one{code: 1, stderr: "disk"}, Failed, "disk"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Runner{test.sandbox}.WithPatch(t.Context(), "x", finished)
			require.NoError(t, err)
			require.Equal(t, test.want, got.Reason)
			require.Contains(t, got.Detail, test.detail)
		})
	}
	for _, lost := range []error{sandbox.ErrStopped, sandbox.ErrNotFound} {
		_, err := Runner{one{err: lost}}.WithPatch(t.Context(), "x", finished)
		require.ErrorIs(t, err, lost, "a lost sandbox is no failure of the agent")
	}

	ctx, cancel := context.WithCancel(t.Context())
	_, err := Runner{one{err: errors.New("cut off"), after: cancel}}.WithPatch(ctx, "x", finished)
	require.ErrorContains(t, err, "cut off")

	// The time is over just after the change was read.
	ctx, cancel = context.WithCancel(t.Context())
	got, err := Runner{one{out: whole, after: cancel}}.WithPatch(ctx, "x", finished)
	require.NoError(t, err)
	require.Equal(t, Finished, got.Reason, "a change that was read is not lost")
	require.NotEmpty(t, got.Patch)
}

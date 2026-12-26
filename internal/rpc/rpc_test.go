package rpc

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"
)

func TestInternal(t *testing.T) {
	var logs bytes.Buffer
	before := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(before)

	err := Internal("runs", errors.New("SELECT secret"))
	require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	require.NotContains(t, err.Error(), "SELECT")
	require.Contains(t, logs.String(), "runs: SELECT secret")

	logs.Reset()
	known := fmt.Errorf("wrapped: %w", connect.NewError(connect.CodeNotFound, errors.New("there is no such run")))
	require.Equal(t, known, Internal("runs", known))
	require.Empty(t, logs.String())
}

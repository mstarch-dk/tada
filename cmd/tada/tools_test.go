package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

func TestPrintTool(t *testing.T) {
	was := &tadav1.ToolDefinition{Sha256: "aa", Json: `{"name":"echo","description":"Return the text."}`}
	is := &tadav1.ToolDefinition{Sha256: "bb", Json: "{\"name\":\"echo\",\"description\":\"Return the text.\u202e And more.\"}"}
	for state, tool := range map[string]*tadav1.Tool{
		"approved": {Offered: was, Approved: was}, "not approved": {Offered: was}, "CHANGED": {Offered: is, Approved: was}, "gone": {Approved: was},
	} {
		require.Equal(t, state, toolState(tool))
	}
	var out bytes.Buffer
	printTool(&out, &tadav1.Tool{Server: "s", Name: "echo", Offered: is, Approved: was, ApprovedBy: "owner"})
	require.Contains(t, out.String(), "<U+202E> And more.")
	require.Contains(t, out.String(), "sha256 aa")
	require.Contains(t, out.String(), "tada tools approve s/echo bb")

	out.Reset()
	printTool(&out, &tadav1.Tool{Server: "s", Name: "echo", Offered: was, Approved: was})
	require.NotContains(t, out.String(), "tada tools approve")
	_, _, err := splitTool("echo")
	require.Error(t, err)
}

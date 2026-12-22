package rule

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompile(t *testing.T) {
	for text, want := range map[string]string{
		"result.complete && size(result.found) == 0": "",
		"result.found.all(s, s.line > 0)":            "",
		"result.Complete":                            "undefined field 'Complete'",
		"result.commands.all(c, true)":               "undefined field 'commands'",
		"size(result.found)":                         "not true or false",
		"result.found == 0":                          "no matching overload",
		"complete":                                   "undeclared reference",
		"result.complete &&":                         "Syntax error",
	} {
		_, err := Compile(text, Secrets{})
		if want == "" {
			require.NoError(t, err, text)
		} else {
			require.ErrorContains(t, err, want, text)
		}
	}
	for check, result := range Results {
		_, err := Compile("true", result)
		require.NoError(t, err, check)
	}
}

func TestPasses(t *testing.T) {
	r, err := Compile("result.commands.all(c, c.exit_code / c.exit_code == 1)", Commands{})
	require.NoError(t, err)
	good, err := r.Passes(Commands{Commands: []Command{{ExitCode: 2}}})
	require.NoError(t, err)
	require.True(t, good)
	_, err = r.Passes(Commands{Commands: []Command{{}}})
	require.ErrorContains(t, err, "division by zero", "an error, and neither passed nor failed")
	_, err = r.Passes(Secrets{})
	require.Error(t, err)

	// Many names are no problem, but a rule without an end is.
	many := Files{Links: strings.Split(strings.Repeat("x", 20_000), "")}
	r, err = Compile("result.links.all(l, l == 'x')", Files{})
	require.NoError(t, err)
	good, err = r.Passes(many)
	require.NoError(t, err)
	require.True(t, good)
	r, err = Compile("result.links.all(a, result.links.all(b, a == b))", Files{})
	require.NoError(t, err)
	_, err = r.Passes(many)
	require.ErrorContains(t, err, "cost limit")
}

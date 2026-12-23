package changelimits

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProblems(t *testing.T) {
	many := map[string]int64{}
	for i := range MaxFiles + 1 {
		many[fmt.Sprint(i)] = 1
	}
	for name, test := range map[string]struct {
		sizes map[string]int64
		want  []string
	}{
		"fits":      {map[string]int64{"a": MaxFile, "b": MaxFile, "c": MaxFile, "gone": 0}, nil},
		"files":     {many, []string{"changes 2001 files"}},
		"one file":  {map[string]int64{"a.bin": MaxFile + 1, "b": 1}, []string{"at most 10 MB. Too large: a.bin."}},
		"together":  {map[string]int64{"a": MaxFile, "b": MaxFile, "c": MaxFile, "d": MaxFile - 1}, []string{"39 MB in all, and at most 32 are allowed. The largest: "}},
		"long path": {map[string]int64{strings.Repeat("x", maxName+1): 1}, []string{"too long"}},
	} {
		t.Run(name, func(t *testing.T) {
			problems := Problems(test.sizes)
			require.Len(t, problems, len(test.want))
			for i, want := range test.want {
				require.Contains(t, problems[i], want)
			}
		})
	}
}

func TestList(t *testing.T) {
	require.Equal(t, `a b, "c\x1b[2J"`, List([]string{"a b", "c\x1b[2J"}))
	require.Contains(t, List(make([]string, 12)), "and 2 more")
}

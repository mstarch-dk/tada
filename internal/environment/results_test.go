package environment

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadResults(t *testing.T) {
	for name, test := range map[string]struct {
		format  Format
		content string
		want    Outcomes // nil: an error
	}{
		"go": {"go", `go: downloading x
{"Action":"run","Package":"a/b","Test":"TestX"}
{"Action":"output","Package":"a/b","Test":"TestX","Output":"{"}
{"Action":"pass","Package":"a/b","Test":"TestX"}
{"Action":"skip","Package":"a/b","Test":"TestS"}
{"Action":"fail","Package":"a/b","Test":"TestY/sub"}
{"Action":"fail","Package":"a/b"}
{"Action":"skip","Package":"a/empty"}`, Outcomes{"a/b.TestX": Passed, "a/b.TestS": Skipped, "a/b.TestY/sub": Failed}},
		"go, does not compile": {"go", `{"Action":"pass","Package":"a/b","Test":"TestX"}
{"Action":"fail","Package":"a"}`, Outcomes{"a/b.TestX": Passed, "a": Failed}},
		"go, ended in the middle": {"go", `{"Action":"run","Package":"a","Test":"TestX"}`, Outcomes{"a.TestX": Failed}},
		"go, cut off":             {"go", `{"Action":"pass","Pack`, nil},
		"go, empty":               {"go", ``, nil},
		"junit": {JUnit, `<?xml version="1.0"?><testsuites><testsuite name="s"><testsuite name="inner">
<testcase classname="c" name="ok"/><testcase name="plain"/>
<testcase classname="c" name="bad"><failure>x</failure></testcase>
<testcase classname="c" name="broken"><error/></testcase>
<testcase classname="c" name="later"><skipped/></testcase>
<testcase classname="c" name="twice"><failure/></testcase><testcase classname="c" name="twice"/>
</testsuite></testsuite></testsuites>`, Outcomes{"c.ok": Passed, "plain": Passed, "c.bad": Failed, "c.broken": Failed, "c.later": Skipped, "c.twice": Failed}},
		"junit, cut off": {JUnit, `<testsuites><testcase name="a"/>`, nil},
		"junit, empty":   {JUnit, `<testsuites/>`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			outcomes, unfinished, err := readResults(test.format, []report{{content: []byte(test.content)}})
			if test.want == nil {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, outcomes)
			if name == "go, ended in the middle" {
				require.Equal(t, []string{"a.TestX"}, unfinished)
			} else {
				require.Empty(t, unfinished, "it failed, and did not only not end")
			}
		})
	}
}

// TestSeveralReports: one command, and a report for each part of the repository.
func TestSeveralReports(t *testing.T) {
	const (
		one   = `<testsuite><testcase name="both"/><testcase name="a"/><testcase name="later"><skipped/></testcase></testsuite>`
		two   = `<testsuite><testcase name="both"><failure/></testcase><testcase name="b"/><testcase name="later"/></testsuite>`
		open  = `{"Action":"run","Package":"p","Test":"T"}`
		ended = `{"Action":"fail","Package":"p","Test":"T"}`
	)
	read := func(format Format, contents ...string) (Outcomes, []string, error) {
		var reports []report
		for i, content := range contents {
			reports = append(reports, report{name: string(rune('a' + i)), content: []byte(content)})
		}
		return readResults(format, reports)
	}
	for _, order := range [][]string{{one, two}, {two, one}} {
		outcomes, _, err := read(JUnit, order...)
		require.NoError(t, err)
		require.Equal(t, Outcomes{"both": Failed, "a": Passed, "b": Passed, "later": Skipped}, outcomes, "the worse one counts")
	}
	for _, bad := range []string{"", "<testsuite/>", "<testsuite><testcase"} {
		_, _, err := read(JUnit, one, bad)
		require.ErrorContains(t, err, `in the report "b"`, "%q must not hide behind a good one", bad)
	}
	_, _, err := read(JUnit)
	require.ErrorContains(t, err, "there is no report")
	_, _, err = read("other", one)
	require.ErrorContains(t, err, "unknown format")

	_, unfinished, err := read("go", open, open)
	require.NoError(t, err)
	require.Equal(t, []string{"p.T"}, unfinished)
	_, unfinished, err = read("go", open, ended)
	require.NoError(t, err)
	require.Empty(t, unfinished, "it also failed")
}

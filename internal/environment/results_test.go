package environment

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseResults(t *testing.T) {
	for name, test := range map[string]struct {
		format  Format
		content string
		want    Outcomes // nil: an error
	}{
		"go": {GoJSON, `go: downloading x
{"Action":"run","Package":"a/b","Test":"TestX"}
{"Action":"output","Package":"a/b","Test":"TestX","Output":"{"}
{"Action":"pass","Package":"a/b","Test":"TestX"}
{"Action":"skip","Package":"a/b","Test":"TestS"}
{"Action":"fail","Package":"a/b","Test":"TestY/sub"}
{"Action":"fail","Package":"a/b"}
{"Action":"skip","Package":"a/empty"}`, Outcomes{"a/b.TestX": Passed, "a/b.TestS": Skipped, "a/b.TestY/sub": Failed}},
		"go, does not compile": {GoJSON, `{"Action":"pass","Package":"a/b","Test":"TestX"}
{"Action":"fail","Package":"a"}`, Outcomes{"a/b.TestX": Passed, "a": Failed}},
		"go, ended in the middle": {GoJSON, `{"Action":"run","Package":"a","Test":"TestX"}`, Outcomes{"a.TestX": Failed}},
		"go, cut off":             {GoJSON, `{"Action":"pass","Pack`, nil},
		"go, empty":               {GoJSON, ``, nil},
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
			outcomes, err := ParseResults(test.format, []byte(test.content))
			if test.want == nil {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, outcomes)
			_, unfinished, err := readResults(test.format, []byte(test.content))
			require.NoError(t, err)
			if name == "go, ended in the middle" {
				require.Equal(t, []string{"a.TestX"}, unfinished)
			} else {
				require.Empty(t, unfinished, "it failed, and did not only not end")
			}
		})
	}
}

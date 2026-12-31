package dotnet

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/language"
)

const (
	passed, skipped, failed = language.Passed, language.Skipped, language.Failed
	completed               = `<ResultSummary outcome="Completed"><Counters total="%d"/></ResultSummary>`
)

// file makes a TRX file. Each test is: id, class, method, shown name, outcome.
func file(summary string, tests ...[5]string) string {
	var results, definitions strings.Builder
	escape := strings.NewReplacer("&", "&amp;", "<", "&lt;", `"`, "&quot;").Replace
	for _, t := range tests {
		fmt.Fprintf(&results, `<UnitTestResult testId="%s" testName="%s" outcome="%s"/>`, t[0], escape(t[3]), t[4])
		fmt.Fprintf(&definitions, `<UnitTest id="%s"><TestMethod className="%s" name="%s"/></UnitTest>`, t[0], escape(t[1]), escape(t[2]))
	}
	if strings.Contains(summary, "%d") {
		summary = fmt.Sprintf(summary, len(tests))
	}
	return "\xef\xbb\xbf" + `<?xml version="1.0" encoding="utf-8"?><TestRun xmlns="http://microsoft.com/schemas/VisualStudio/TeamTest/2010"><Results>` +
		results.String() + "</Results><TestDefinitions>" + definitions.String() + "</TestDefinitions>" + summary + "</TestRun>"
}

// TestNames has what the adapters wrote on 2026-12-31: xUnit 2.9.3, NUnit 4.4 and
// MSTest 4.0.
func TestNames(t *testing.T) {
	for _, test := range [][4]string{
		{"A.B.Child", "Plain", "A.B.Child.Plain", "A.B.Child.Plain"},
		{"A.B.Child", "Th", "A.B.Child.Th(x: 1)", "A.B.Child.Th(x: 1)"},
		{"A.B.Child", "Dots", `A.B.Child.Dots(s: "a.b(c", d: 1.5)`, `A.B.Child.Dots(s: "a.b(c", d: 1.5)`},
		{"A.B.Child+Nested", "Inner", "A.B.Child+Nested.Inner", "A.B.Child+Nested.Inner"},
		{"A.B.Child", "Renamed", "a name in words", "A.B.Child.Renamed: a name in words"},
		{"A.B.Child", "Th2", "named theory(x: 1)", "A.B.Child.Th2: named theory(x: 1)"},
		{"A.B.Child", "Plain", "Plain", "A.B.Child.Plain"},
		{"A.B.Child", "Plain", "Plainer", "A.B.Child.Plain: Plainer"},
		{"A.B.Child", `Th(1.5d,"a.b")`, `Th(1.5d,"a.b")`, `A.B.Child.Th(1.5d,"a.b")`},
		{"A.B.Fix(2)", "P", "P", "A.B.Fix(2).P"},
		{"A.B.Child", "own name", "own name", "A.B.Child.own name"},
		{"A.B.Child", "Th", "Th (1)", "A.B.Child.Th (1)"},
		{"", "", "alone", "alone"},
	} {
		require.Equal(t, test[3], testName(test[0], test[1], test[2]))
	}
}

func TestReadTRX(t *testing.T) {
	const crash = `<ResultSummary outcome="Failed"><Counters total="%d"/><RunInfos><RunInfo outcome="Error"><Text>The active test run was aborted. Reason: Test host process crashed</Text></RunInfo></RunInfos></ResultSummary>`
	good := [5]string{"1", "A.T", "Good", "A.T.Good", "Passed"}
	bad := [5]string{"2", "A.T", "Bad", "A.T.Bad", "Failed"}
	for name, test := range map[string]struct {
		content string
		want    language.Outcomes // nil: an error
	}{
		"all outcomes": {file(`<ResultSummary outcome="Failed"><Counters total="%d"/><RunInfos><RunInfo outcome="Error"><Text>A.T.Bad [FAIL]</Text></RunInfo></RunInfos></ResultSummary>`,
			good, bad, [5]string{"3", "A.T", "Later", "A.T.Later", "NotExecuted"}, [5]string{"4", "A.T", "Odd", "A.T.Odd", "Timeout"}, [5]string{"5", "A.T", "None", "A.T.None", ""}),
			language.Outcomes{"A.T.Good": passed, "A.T.Bad": failed, "A.T.Later": skipped, "A.T.Odd": failed, "A.T.None": failed}},
		"cases that look the same": {file(`<ResultSummary outcome="Failed"><Counters total="%d"/></ResultSummary>`,
			[5]string{"9", "A.T", "Long", `A.T.Long(s: "aa"···)`, "Failed"}, [5]string{"8", "A.T", "Long", `A.T.Long(s: "aa"···)`, "Passed"}),
			language.Outcomes{`A.T.Long(s: "aa"···)`: passed, `A.T.Long(s: "aa"···) #2`: failed}},
		"cases of one test that look the same": {file(`<ResultSummary outcome="Failed"><Counters total="%d"/></ResultSummary>`,
			[5]string{"9", "A.T", "Obj", "A.T.Obj(o: Order)", "Passed"}, [5]string{"9", "A.T", "Obj", "A.T.Obj(o: Order)", "Failed"}),
			language.Outcomes{"A.T.Obj(o: Order)": failed, "A.T.Obj(o: Order) #2": passed}},
		"inner results": {`<TestRun><Results><UnitTestResult testId="1" testName="Rows" outcome="Failed"><InnerResults><UnitTestResult testId="1" testName="Rows (1)" outcome="Passed"/><UnitTestResult testId="1" testName="Rows (2)" outcome="Failed"/></InnerResults></UnitTestResult></Results><TestDefinitions><UnitTest id="1"><TestMethod className="A.T" name="Rows"/></UnitTest></TestDefinitions>` + fmt.Sprintf(completed, 3) + `</TestRun>`,
			language.Outcomes{"A.T.Rows": failed, "A.T.Rows (1)": passed, "A.T.Rows (2)": failed}},
		"crashed at once":            {file(crash), nil},
		"crashed later":              {file(crash, good), nil},
		"crashed after a failure":    {file(crash, good, bad), nil},
		"failed without a test":      {file(`<ResultSummary outcome="Failed"><Counters total="%d"/></ResultSummary>`, good), nil},
		"fewer tests than it counts": {file(`<ResultSummary outcome="Completed"><Counters total="2"/></ResultSummary>`, good), nil},
		"no summary":                 {file("", good), nil},
		"cut off":                    {strings.TrimSuffix(file(completed, good), "</TestRun>"), nil},
		"two in one file":            {file(completed, good) + "<TestRun/>", nil},
		"another format":             {`<testsuites><testcase name="a"/></testsuites>`, nil},
		"empty":                      {"", nil},
	} {
		t.Run(name, func(t *testing.T) {
			got := language.Outcomes{}
			unfinished, err := readTRX([]byte(test.content), got)
			if test.want == nil {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Empty(t, unfinished)
			require.Equal(t, test.want, got)
		})
	}
}

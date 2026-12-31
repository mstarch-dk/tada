package dotnet

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"tada/internal/language"
)

// result is one UnitTestResult of a TRX file.
type result struct {
	Test    string   `xml:"testId,attr"`
	Shown   string   `xml:"testName,attr"`
	Outcome string   `xml:"outcome,attr"`
	Inner   []result `xml:"InnerResults>UnitTestResult"`
}

// trx is what dotnet test writes with its logger trx: one file for each test
// project and target framework.
type trx struct {
	XMLName xml.Name `xml:"TestRun"`
	Results []result `xml:"Results>UnitTestResult"`
	Tests   []struct {
		ID     string `xml:"id,attr"`
		Method struct {
			Class string `xml:"className,attr"`
			Name  string `xml:"name,attr"`
		} `xml:"TestMethod"`
	} `xml:"TestDefinitions>UnitTest"`
	Summary *struct {
		Outcome  string `xml:"outcome,attr"`
		Counters struct {
			Total int `xml:"total,attr"`
		} `xml:"Counters"`
		Infos []string `xml:"RunInfos>RunInfo>Text"`
	} `xml:"ResultSummary"`
}

// readTRX finds no unfinished tests: of a run that crashed, the file has only the
// tests that ended before. So such a file is an error, also when all of them passed.
func readTRX(content []byte, o language.Outcomes) (unfinished []string, err error) {
	decoder := xml.NewDecoder(strings.NewReader(string(content)))
	var run trx
	if err := decoder.Decode(&run); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("something follows the end of the report")
	}
	if run.Summary == nil {
		return nil, errors.New("the report has no summary")
	}
	for _, text := range run.Summary.Infos {
		if strings.Contains(text, "test run was aborted") {
			return nil, errors.New(strings.TrimSpace(text))
		}
	}

	type method struct{ class, name string }
	methods := map[string]method{}
	for _, t := range run.Tests {
		methods[t.ID] = method{t.Method.Class, t.Method.Name}
	}
	type one struct {
		test    string
		outcome language.Outcome
	}
	byName := map[string][]one{}
	count, failed := 0, false
	var add func(results []result)
	add = func(results []result) {
		for _, r := range results {
			m := methods[r.Test]
			outcome := outcomeOf(r.Outcome)
			name := testName(m.class, m.name, r.Shown)
			byName[name] = append(byName[name], one{r.Test, outcome})
			count, failed = count+1, failed || outcome == language.Failed
			add(r.Inner)
		}
	}
	add(run.Results)
	switch outcome := run.Summary.Outcome; {
	case count < run.Summary.Counters.Total:
		return nil, fmt.Errorf("the report counts %d tests, and has %d", run.Summary.Counters.Total, count)
	case outcome != "Completed" && outcome != "Passed" && !failed:
		return nil, fmt.Errorf("the run ended with %q, but no test failed", outcome)
	}
	for name, all := range byName {
		// Two cases can look the same, because long values are cut and objects show only
		// their type. Each keeps a name, or one could disappear behind the other. The
		// order in the file is that in which they ended, so it does not count.
		slices.SortFunc(all, func(a, b one) int {
			return strings.Compare(a.test+" "+string(a.outcome), b.test+" "+string(b.outcome))
		})
		for i, r := range all {
			if i > 0 {
				o.Add(fmt.Sprintf("%s #%d", name, i+1), r.outcome)
			} else {
				o.Add(name, r.outcome)
			}
		}
	}
	return nil, nil
}

// outcomeOf takes every word that it does not know for a failure.
func outcomeOf(word string) language.Outcome {
	switch word {
	case "Passed":
		return language.Passed
	case "NotExecuted":
		return language.Skipped
	}
	return language.Failed
}

// testName begins with the class and the method, which lead to the code, and keeps
// the values of a case. The shown name has them in some frameworks: xUnit shows
// A.B.Test(x: 1), NUnit Test(1) and MSTest Test (1). A person can also give a test
// a name in words, which need not be the only one of its kind.
func testName(class, method, shown string) string {
	begins := func(start string) bool {
		rest, ok := strings.CutPrefix(shown, start)
		next, _ := utf8.DecodeRuneInString(rest)
		return ok && (rest == "" || next != '_' && next != '.' && !unicode.IsLetter(next) && !unicode.IsDigit(next))
	}
	switch full := class + "." + method; {
	case class == "" || method == "" || begins(full):
		return shown
	case begins(method):
		return class + "." + shown
	default:
		return full + ": " + shown
	}
}

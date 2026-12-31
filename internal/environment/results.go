package environment

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"tada/internal/language"
	"tada/internal/language/languages"
)

// Format of the results of tests.
type Format string

// JUnit is XML, which most tools can write. A provider can read another format.
const JUnit Format = "junit"

// formats has every format that tada reads.
func formats(all language.Set) map[Format]*language.Report {
	found := map[Format]*language.Report{JUnit: {Format: string(JUnit), Ending: ".xml", Read: readJUnit}}
	for _, report := range all.Reports() {
		found[Format(report.Format)] = report
	}
	return found
}

// What a provider returns, and what the rest of tada calls it.
type (
	// Outcome of one test.
	Outcome = language.Outcome
	// Outcomes by the name of the test. They are claims and not proof.
	Outcomes = language.Outcomes
)

// The outcomes, from best to worst.
const (
	Passed  = language.Passed
	Skipped = language.Skipped
	Failed  = language.Failed
)

// report is one file that a test command wrote to $RESULTS.
type report struct {
	name    string // below $RESULTS; empty when that is the file
	content []byte
}

// readResults reads all reports of one command. A test that is in two of them keeps
// the worse outcome. One report that is broken or has no test spoils them all: a
// part that crashed must not hide behind the good ones. unfinished are the tests
// that began and did not end. In the outcomes they have failed.
func readResults(format Format, reports []report) (outcomes Outcomes, unfinished []string, err error) {
	known := formats(languages.All)[format]
	if known == nil {
		return nil, nil, fmt.Errorf("results of the tests: unknown format %q", format)
	}
	if len(reports) == 0 {
		return nil, nil, errors.New("results of the tests: there is no report")
	}
	outcomes = Outcomes{}
	open, failed := map[string]bool{}, map[string]bool{}
	for _, r := range reports {
		one := Outcomes{}
		began, err := known.Read(r.content, one)
		if err == nil && len(one) == 0 {
			err = errors.New("no tests")
		}
		if err != nil {
			return nil, nil, fmt.Errorf("results of the tests: %w", errors.Join(err, r.where()))
		}
		for _, name := range began {
			open[name] = true
		}
		for name, outcome := range one {
			outcomes.Add(name, outcome)
			failed[name] = failed[name] || outcome == Failed && !slices.Contains(began, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(open)) {
		if !failed[name] { // or it failed in another report
			unfinished = append(unfinished, name)
		}
	}
	return outcomes, unfinished, nil
}

// where names the file among several. Untrusted code chose the name.
func (r report) where() error {
	if r.name == "" {
		return nil
	}
	return fmt.Errorf("in the report %q", r.name)
}

// readJUnit finds no unfinished tests: the format has no place for them.
func readJUnit(content []byte, o Outcomes) (unfinished []string, err error) {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "testcase" {
			continue
		}
		var test struct {
			Class   string    `xml:"classname,attr"`
			File    string    `xml:"file,attr"`
			Name    string    `xml:"name,attr"`
			Failure *struct{} `xml:"failure"`
			Error   *struct{} `xml:"error"`
			Skipped *struct{} `xml:"skipped"`
		}
		if err := decoder.DecodeElement(&test, &start); err != nil {
			return nil, err
		}
		outcome := Passed
		switch {
		case test.Failure != nil || test.Error != nil:
			outcome = Failed
		case test.Skipped != nil:
			outcome = Skipped
		}
		o.Add(strings.TrimPrefix(test.Class+"."+test.Name, "."), outcome)
	}
}

package environment

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"tada/internal/language"
	"tada/internal/language/languages"
)

// Format of the results of tests.
type Format string

// JUnit is XML, which most tools can write. A provider can read another format.
const JUnit Format = "junit"

// readers has every format that tada reads.
func readers(all language.Set) map[Format]func([]byte, Outcomes) error {
	found := map[Format]func([]byte, Outcomes) error{JUnit: readJUnit}
	for _, report := range all.Reports() {
		found[Format(report.Format)] = report.Read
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

// ParseResults reads what a test command wrote to $RESULTS. No test at all is
// an error.
func ParseResults(format Format, content []byte) (Outcomes, error) {
	outcomes := Outcomes{}
	err := fmt.Errorf("unknown format %q", format)
	if read := readers(languages.All)[format]; read != nil {
		err = read(content, outcomes)
	}
	if err == nil && len(outcomes) == 0 {
		err = errors.New("no tests")
	}
	if err != nil {
		return nil, fmt.Errorf("results of the tests: %w", err)
	}
	return outcomes, nil
}

func readJUnit(content []byte, o Outcomes) error {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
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
			return err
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

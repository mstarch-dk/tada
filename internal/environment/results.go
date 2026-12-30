package environment

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// Format of the results of tests.
type Format string

// The formats that tada reads.
const (
	GoJSON Format = "go"    // go test -json
	JUnit  Format = "junit" // XML, which most other tools can write
)

// Outcome of one test.
type Outcome string

// The outcomes, from best to worst.
const (
	Passed  Outcome = "passed"
	Skipped Outcome = "skipped"
	Failed  Outcome = "failed"
)

// Outcomes by the name of the test. They come from the code under test, so they
// are claims and not proof (threat T18): a caller that judges must compare them
// with the exit code and with the tests it expects.
type Outcomes map[string]Outcome

// add keeps the worst outcome of tests with the same name.
func (o Outcomes) add(name string, outcome Outcome) {
	worse := map[Outcome]int{"": 0, Passed: 1, Skipped: 2, Failed: 3}
	if worse[outcome] > worse[o[name]] {
		o[name] = outcome
	}
}

// count the tests with an outcome.
func (o Outcomes) count(outcome Outcome) (n int) {
	for _, other := range o {
		if other == outcome {
			n++
		}
	}
	return n
}

// ParseResults reads what a test command wrote to $RESULTS. No test at all is
// an error.
func ParseResults(format Format, content []byte) (Outcomes, error) {
	outcomes, _, err := readResults(format, content)
	return outcomes, err
}

// readResults also returns the tests that began and did not end. In the outcomes they
// have failed.
func readResults(format Format, content []byte) (outcomes Outcomes, unfinished []string, err error) {
	outcomes = Outcomes{}
	switch format {
	case GoJSON:
		unfinished, err = outcomes.readGo(content)
	case JUnit:
		err = outcomes.readJUnit(content)
	default:
		err = fmt.Errorf("unknown format %q", format)
	}
	if err == nil && len(outcomes) == 0 {
		err = errors.New("no tests")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("results of the tests: %w", err)
	}
	return outcomes, unfinished, nil
}

func (o Outcomes) readGo(content []byte) (unfinished []string, err error) {
	lines := bufio.NewScanner(bytes.NewReader(content))
	lines.Buffer(nil, len(content)+1)
	started, broken := map[string]bool{}, map[string]bool{}
	for lines.Scan() {
		// Make and the compiler write lines of their own in between.
		if !bytes.HasPrefix(lines.Bytes(), []byte("{")) {
			continue
		}
		var event struct{ Action, Package, Test string }
		if err := json.Unmarshal(lines.Bytes(), &event); err != nil {
			return nil, err
		}
		name := event.Package
		if event.Test != "" {
			name += "." + event.Test
		}
		switch event.Action {
		case "run":
			started[name] = true
		case "pass", "skip":
			delete(started, name)
			if event.Test != "" {
				o.add(name, map[string]Outcome{"pass": Passed, "skip": Skipped}[event.Action])
			}
		case "fail":
			delete(started, name)
			if event.Test == "" {
				broken[name] = true
			} else {
				o.add(name, Failed)
			}
		}
	}
	for name := range started { // ended in the middle, for example with os.Exit
		if o[name] != Failed { // or an earlier test with this name failed
			unfinished = append(unfinished, name)
		}
		o.add(name, Failed)
	}
	// A package that fails without a failed test, such as one that does not
	// compile.
	for name := range broken {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(o)), func(test string) bool {
			return o[test] == Failed && strings.HasPrefix(test, name+".")
		}) {
			o.add(name, Failed)
		}
	}
	return unfinished, lines.Err()
}

func (o Outcomes) readJUnit(content []byte) error {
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
		o.add(strings.TrimPrefix(test.Class+"."+test.Name, "."), outcome)
	}
}

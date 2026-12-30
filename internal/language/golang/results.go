package golang

import (
	"bufio"
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"tada/internal/language"
)

// readJSON reads the output of go test -json.
func readJSON(content []byte, o language.Outcomes) (unfinished []string, err error) {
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
				o.Add(name, map[string]language.Outcome{"pass": language.Passed, "skip": language.Skipped}[event.Action])
			}
		case "fail":
			delete(started, name)
			if event.Test == "" {
				broken[name] = true
			} else {
				o.Add(name, language.Failed)
			}
		}
	}
	for name := range started { // ended in the middle, for example with os.Exit
		if o[name] != language.Failed { // or an earlier test with this name failed
			unfinished = append(unfinished, name)
		}
		o.Add(name, language.Failed)
	}
	// A package that fails without a failed test, such as one that does not
	// compile.
	for name := range broken {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(o)), func(test string) bool {
			return o[test] == language.Failed && strings.HasPrefix(test, name+".")
		}) {
			o.Add(name, language.Failed)
		}
	}
	return unfinished, lines.Err()
}

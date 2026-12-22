package gates

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	quarantinelists "tada/definitions/quarantine"
)

// quarantine has the tests of a repository that a person has marked as unstable,
// by the name that they have in a report.
type quarantine map[string]unstable

type unstable struct {
	Test   string `yaml:"test"`
	Reason string `yaml:"reason"`
	Since  string `yaml:"since"`
}

// QuarantineLists has <environment>.yaml for each repository with a list. They
// belong to tada and never come from the repository that is judged: a change
// there must not reach them.
var QuarantineLists fs.FS = quarantinelists.Files

var day = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// quarantineOf reads the list of a repository, by the name of its environment.
// Most have none.
func quarantineOf(lists fs.FS, repository string) (quarantine, error) {
	content, err := fs.ReadFile(lists, repository+".yaml")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []unstable
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&entries); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("quarantine list of %s: %w", repository, err)
	}
	found := quarantine{}
	for _, entry := range entries {
		if entry.Test == "" || strings.TrimSpace(entry.Reason) == "" || !day.MatchString(entry.Since) {
			return nil, fmt.Errorf("quarantine list of %s: %q needs test, reason, and since as YYYY-MM-DD", repository, entry.Test)
		}
		if _, twice := found[entry.Test]; twice {
			return nil, fmt.Errorf("quarantine list of %s: %q is there twice", repository, entry.Test)
		}
		found[entry.Test] = entry
	}
	return found, nil
}

// reasons tells the approver about tests that failed, the first ones each with
// its reason.
func (q quarantine) reasons(names []string) []string {
	const most = 10
	var texts []string
	for _, name := range names[:min(len(names), most)] {
		texts = append(texts, fmt.Sprintf("What %s covers. It failed, and may have found a real defect. It is on the quarantine list since %s: %s",
			list([]string{name}), q[name].Since, q[name].Reason))
	}
	if len(names) > most {
		texts = append(texts, fmt.Sprintf("What %d more tests on the quarantine list cover, which failed too.", len(names)-most))
	}
	return texts
}

// quarantined returns the tests on the list that failed.
func (r Result) quarantined() []string {
	var names []string
	for _, comparison := range r.Comparison {
		names = append(names, comparison.Quarantined...)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

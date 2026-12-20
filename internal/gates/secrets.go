package gates

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Secret is a place where gitleaks found something. What it found is not here.
type Secret struct {
	Rule string `json:"rule"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// The scan has the changed files in two directories. So no file of the
// repository is where gitleaks looks for its settings, and what main has already
// can be told apart. The sandbox has run nothing of the repository.
const (
	oldFiles = "old/"
	newFiles = "new/"
	scan     = "/usr/local/bin/gitleaks dir --no-banner --log-level=error --exit-code=0 --ignore-gitleaks-allow" +
		" --report-format=json --report-path=- ."
)

// secrets looks for secrets that the changed files did not have before.
func (j *job) secrets(ctx context.Context, changed []string) (Result, error) {
	isChanged := func(path string) bool { _, found := slices.BinarySearch(changed, path); return found }
	content := files{}.with(j.before.files.filter(isChanged), oldFiles).with(j.after.files.filter(isChanged), newFiles)
	result := Result{Gate: Secrets, NotChecked: []string{
		"Secrets without a known form, and those in images, archives and lock files.",
		"Earlier commits of the branch, and the messages of commits.",
	}}
	err := j.in(ctx, "secrets", content, 1, false, func(p place) error {
		// Not p.run: its output has the secrets, and must not be stored.
		found, err := p.Run(ctx, scan)
		if err != nil {
			return err
		}
		if found.ExitCode != 0 {
			return fmt.Errorf("gitleaks ended with %d. Is the snapshot older than the gates? Then build it again", found.ExitCode)
		}
		result.Commands = []Command{{Run: scan, Seconds: found.Duration.Seconds(), Output: "left out, because it has the secrets"}}
		var problems []string
		if result.Secrets, err = newSecrets(found.Output); err != nil {
			problems = []string{"The scan found too much to read."}
		}
		var places []string
		for _, secret := range result.Secrets {
			places = append(places, fmt.Sprintf("%s, line %d (%s)", secret.File, secret.Line, secret.Rule))
		}
		if len(places) > 0 {
			problems = append(problems, "These look like secrets: "+list(places)+". Take them out. A test can put a fake one together from two parts.")
		}
		result.judge(problems, "No new secrets in the changed files.")
		return nil
	})
	return result, err
}

// newSecrets reads the report of gitleaks and leaves out what was there before.
func newSecrets(report string) ([]Secret, error) {
	var leaks []struct {
		RuleID, File, Secret string
		StartLine            int
	}
	if err := json.Unmarshal([]byte(report), &leaks); err != nil {
		// Without the text of the error, which can have a part of a secret.
		return nil, fmt.Errorf("the report of gitleaks cannot be read")
	}
	known := map[string]bool{}
	for _, leak := range leaks {
		if strings.HasPrefix(leak.File, oldFiles) {
			known[leak.Secret] = true
		}
	}
	var found []Secret
	for _, leak := range leaks {
		if name, ok := strings.CutPrefix(leak.File, newFiles); ok && !known[leak.Secret] {
			found = append(found, Secret{Rule: leak.RuleID, File: name, Line: leak.StartLine})
		}
	}
	slices.SortFunc(found, func(a, b Secret) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule))
	})
	return found, nil
}

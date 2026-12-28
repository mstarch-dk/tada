package gates

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tada/internal/gates/rule"
)

// Secret is a place where gitleaks found something.
type Secret = rule.Secret

// The scan has the changed files in two directories. So no file of the
// repository is where gitleaks looks for its settings, and what main has already
// can be told apart. The sandbox has run nothing of the repository.
const (
	oldFiles = "old/"
	newFiles = "new/"
	scan     = "/usr/local/bin/gitleaks dir --no-banner --log-level=error --exit-code=0 --ignore-gitleaks-allow" +
		" --report-format=json --report-path=" + scanReport + " ."
	// Not its output, of which only the end is kept.
	scanReport = "/tmp/gitleaks.json"
)

// secrets looks for secrets that the changed files did not have before.
func (j *job) secrets(ctx context.Context) (Result, error) {
	changed := changes(j.before.files, j.after.files)
	isChanged := func(path string) bool { _, found := slices.BinarySearch(changed, path); return found }
	content := files{}.with(j.before.files.filter(isChanged), oldFiles).with(j.after.files.filter(isChanged), newFiles)
	result := Result{NotChecked: []string{
		"Secrets without a known form, and those in images, archives and lock files.",
		"Earlier commits of the branch, and the messages of commits.",
	}}
	err := j.in(ctx, content, 1, false, func(p place) error {
		// Not p.run: its output has the secrets, and must not be stored.
		found, err := p.Run(ctx, scan)
		if err != nil {
			return err
		}
		result.Commands = []Command{{Run: scan, ExitCode: found.ExitCode, Seconds: found.Duration.Seconds(), Output: "left out, because it can have the secrets"}}
		if found.ExitCode == 124 || found.ExitCode == 137 {
			return j.judge(Secrets, &result, rule.Secrets{}, []string{"The scan took too long or too much memory."}, "")
		}
		if found.ExitCode != 0 {
			return fmt.Errorf("gitleaks ended with %d. Is the snapshot older than the gates? Then build it again", found.ExitCode)
		}
		report, ok, err := p.Read(ctx, scanReport)
		if err != nil {
			return err
		}
		var problems []string
		result.Secrets, err = newSecrets(report)
		complete := err == nil && ok
		if !complete {
			problems = []string{"The scan found too much to read."}
		}
		var places []string
		for _, secret := range result.Secrets {
			places = append(places, fmt.Sprintf("%s, line %d (%s)", secret.File, secret.Line, secret.Rule))
		}
		if len(places) > 0 {
			problems = append(problems, "These look like secrets: "+list(places)+". Take them out. A test can put a fake one together from two parts.")
		}
		return j.judge(Secrets, &result, rule.Secrets{Complete: complete, Found: result.Secrets}, problems, "No new secrets in the changed files.")
	})
	return result, err
}

// SecretsIn says of each text whether gitleaks finds a secret in it, in a sandbox
// of the step of the change. It is for texts of agents that go to GitHub, which
// no gate sees. If the scan does not end, every text counts as one with a secret.
func (r *Runner) SecretsIn(ctx context.Context, change Change, texts []string) ([]bool, error) {
	j, err := r.open(ctx, change)
	if err != nil {
		return nil, err
	}
	content := files{}
	for i, text := range texts {
		content[fmt.Sprintf("%s%d", newFiles, i)] = file{mode: "100644", size: int64(len(text)), made: &text}
	}
	hits := make([]bool, len(texts))
	err = j.in(ctx, content, 1, false, func(p place) error {
		found, err := p.Run(ctx, scan)
		if err != nil {
			return err
		}
		complete := found.ExitCode == 0
		if !complete && found.ExitCode != 124 && found.ExitCode != 137 {
			return fmt.Errorf("gitleaks ended with %d", found.ExitCode)
		}
		var secrets []Secret
		if complete {
			report, ok, err := p.Read(ctx, scanReport)
			if err != nil {
				return err
			}
			secrets, err = newSecrets(report)
			complete = ok && err == nil
		}
		for i := range hits {
			hits[i] = !complete || slices.ContainsFunc(secrets, func(s Secret) bool { return s.File == strconv.Itoa(i) })
		}
		return nil
	})
	return hits, err
}

// newSecrets reads the report of gitleaks and leaves out what was there before.
func newSecrets(report []byte) ([]Secret, error) {
	var leaks []struct {
		RuleID, File, Secret string
		StartLine            int
	}
	if err := json.Unmarshal(report, &leaks); err != nil {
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

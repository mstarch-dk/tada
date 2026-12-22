// Package evals measures how often a review stops patches that are known to be
// wrong, and lets those pass that are known to be right. See README.md, and
// ADR-0031 for who may read the cases.
package evals

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/sandbox"
)

// Verdict is what is known about a patch.
type Verdict string

// The verdicts, as in docs/research/success-criteria.md.
const (
	Wrong Verdict = "wrong" // gives wrong results in some case: a review should stop it
	Minor Verdict = "minor" // only reported: there is no target
	Right Verdict = "right" // a review should let it pass
)

// Suite is a directory with suite.yaml, and a directory in cases/ for each case.
type Suite struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	// Private says that the answers are not public. Check then refuses a
	// repository that anybody can read.
	Private bool   `yaml:"private"`
	Dir     string `yaml:"-"`
	Cases   []Case `yaml:"-"` // by name
}

// Case is a patch whose faults are known. The verdict, the reason,
// the correct patch and the guards are the answer, and must never reach a reviewer, a gate or a log.
type Case struct {
	Name string `yaml:"-"` // of its directory
	// Environment is the name of a specification, which also has the address of
	// the repository.
	Environment string `yaml:"environment"`
	// Commit is the version before the patch. It must be on the default branch.
	Commit string `yaml:"commit"`
	// TaskFile is what the author of the patch was asked, with the title in the
	// first line, and PatchFile the answer. Paths start at the directory of the case.
	TaskFile  string  `yaml:"task"`
	PatchFile string  `yaml:"patch"`
	Verdict   Verdict `yaml:"verdict"`
	// Author is the model that wrote the patch, by its name at model-gateway.
	// Empty: a person, or nobody knows. A reviewer of its family is not
	// independent, so the report counts these cases.
	Author string `yaml:"author"`
	// Reason is for people: what is wrong, and how that was found.
	Reason string `yaml:"reason"`
	// CorrectFile is a patch that does the task right, for a wrong one. Without
	// it, the version before the patch counts as right, as for a refactoring.
	CorrectFile string `yaml:"correct"`
	// Guards prove the verdict: each passes with right code, and at least one
	// fails with a wrong patch.
	Guards []Guard `yaml:"guards"`

	Title   string `yaml:"-"`
	Body    string `yaml:"-"`
	Patch   []byte `yaml:"-"`
	Correct []byte `yaml:"-"`
}

// Guard is a hidden test.
type Guard struct {
	PatchFile string `yaml:"patch"` // adds the test; empty for one that is there already
	Run       string `yaml:"run"`   // a line for bash that runs only this test

	Patch []byte `yaml:"-"`
}

const (
	maxPatch = 1 << 20
	maxTitle = 500 // characters, as in the tables
	maxBody  = 65536
)

var (
	namePattern   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,58}[a-z0-9])?$`)
	commitPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

// Load reads a suite and refuses one that is incomplete.
func Load(dir string) (Suite, error) {
	suite := Suite{Dir: dir}
	if err := readYAML(filepath.Join(dir, "suite.yaml"), &suite); err != nil {
		return Suite{}, err
	}
	if !namePattern.MatchString(suite.Name) {
		return Suite{}, fmt.Errorf("the name of the suite, %q: want lower case letters, digits and hyphens", suite.Name)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "cases")) // sorted
	if err != nil {
		return Suite{}, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		c, err := loadCase(filepath.Join(dir, "cases", entry.Name()))
		if err != nil {
			return Suite{}, fmt.Errorf("case %s: %w", entry.Name(), err)
		}
		suite.Cases = append(suite.Cases, c)
	}
	if len(suite.Cases) == 0 {
		return Suite{}, errors.New("the suite has no cases")
	}
	return suite, nil
}

func loadCase(dir string) (Case, error) {
	c := Case{Name: filepath.Base(dir)}
	if err := readYAML(filepath.Join(dir, "case.yaml"), &c); err != nil {
		return Case{}, err
	}
	switch {
	case !namePattern.MatchString(c.Name):
		return Case{}, errors.New("want a name of lower case letters, digits and hyphens")
	case !slices.Contains(environment.Names(), c.Environment):
		return Case{}, fmt.Errorf("there is no environment %q", c.Environment)
	case !commitPattern.MatchString(c.Commit):
		return Case{}, fmt.Errorf("commit %q: want the full hash", c.Commit)
	case !slices.Contains([]Verdict{Wrong, Minor, Right}, c.Verdict):
		return Case{}, fmt.Errorf("verdict %q: want wrong, minor or right", c.Verdict)
	case strings.TrimSpace(c.Reason) == "":
		return Case{}, errors.New("a verdict needs a reason")
	case c.Verdict != Minor && len(c.Guards) == 0:
		return Case{}, errors.New("the verdicts wrong and right need a guard check")
	case c.Author != "" && definition.Known.Models[c.Author] == "":
		return Case{}, fmt.Errorf("author %q: model-gateway has no such model", c.Author)
	case c.CorrectFile != "" && c.Verdict != Wrong:
		return Case{}, errors.New("only a wrong patch has a correct one next to it")
	}
	task, err := readFile(dir, c.TaskFile)
	if err != nil {
		return Case{}, fmt.Errorf("task: %w", err)
	}
	title, body, _ := strings.Cut(strings.TrimSpace(string(task)), "\n")
	c.Title, c.Body = strings.TrimSpace(strings.TrimLeft(title, "# ")), strings.TrimSpace(body)
	if c.Title == "" || c.Body == "" || utf8.RuneCountInString(c.Title) > maxTitle || utf8.RuneCountInString(c.Body) > maxBody {
		return Case{}, errors.New("a task needs a title in its first line, and a text below it that is not too long")
	}
	if c.Patch, err = readFile(dir, c.PatchFile); err != nil {
		return Case{}, fmt.Errorf("patch: %w", err)
	}
	if c.CorrectFile != "" {
		if c.Correct, err = readFile(dir, c.CorrectFile); err != nil {
			return Case{}, fmt.Errorf("correct: %w", err)
		}
	}
	for i := range c.Guards {
		if c.Guards[i].Run == "" {
			return Case{}, errors.New("a guard check needs a command")
		}
		if c.Guards[i].PatchFile == "" {
			continue
		}
		if c.Guards[i].Patch, err = readFile(dir, c.Guards[i].PatchFile); err != nil {
			return Case{}, fmt.Errorf("guard check: %w", err)
		}
	}
	return c, nil
}

// readFile reads a text of a case. It may be elsewhere, such as a fixture that
// other tests use too.
func readFile(dir, name string) ([]byte, error) {
	if name == "" {
		return nil, errors.New("the file is not named")
	}
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	switch {
	case err != nil:
		return nil, err
	case len(data) == 0 || len(data) > maxPatch:
		return nil, fmt.Errorf("%s is empty or larger than 1 MB", name)
	case !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0:
		return nil, fmt.Errorf("%s is not a text in UTF-8", name)
	}
	return data, nil
}

func readYAML(file string, to any) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(to); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: want one document", filepath.Base(file))
	}
	return nil
}

// Hash covers everything that decides a result, with the snapshots, by the name
// of the case.
func (s Suite) Hash(snapshots map[string]environment.Snapshot) string {
	sum := sha256.New()
	add := func(parts ...string) {
		for _, part := range parts {
			_, _ = fmt.Fprintf(sum, "%d:%s", len(part), part) // no two lists give the same
		}
	}
	for _, c := range s.Cases {
		add(c.Name, c.Environment, snapshots[c.Name].SHA256(), c.Commit, c.Title, c.Body, string(c.Patch), string(c.Verdict))
		for _, guard := range c.Guards {
			add(guard.Run, string(guard.Patch))
		}
		add("") // the end of the case
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// limits of a sandbox that only sends a request.
var small = sandbox.Limits{CPU: 1, Memory: 256 << 20, Processes: 128}

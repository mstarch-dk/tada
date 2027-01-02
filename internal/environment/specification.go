// Package environment gives each repository a place where its code builds and
// its tests run: a specification, a snapshot with everything installed, and a
// report that says how well it works. See README.md.
package environment

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"tada/definitions/environments"
	"tada/internal/language/languages"
	"tada/internal/sandbox"
)

// Specification says what a repository needs. It is a file in
// definitions/environments, named after the repository, and never comes from
// the repository itself: a run could change it there (threat T23).
//
// Commands are lines for bash, in the root of the checkout.
type Specification struct {
	Name string `yaml:"-" json:"name"`
	// Repository is the address of the product, or fixture:<name>.
	Repository string `yaml:"repository" json:"repository"`
	// Host is the name of the product host in the configuration of the services.
	// Empty for the only one that there was before, and for a fixture.
	Host string `yaml:"host" json:"host,omitempty"`
	// Toolchains are the parts of the image to start from, by name and version:
	// images/toolchains/<name>-<version>.Dockerfile. Empty in older snapshots.
	Toolchains map[string]string `yaml:"toolchains" json:"toolchains,omitempty"`
	// Libraries are packages of Debian that only this repository needs, also with
	// programs. They are in the image, because nobody can install one in a run.
	Libraries []string `yaml:"libraries" json:"libraries,omitempty"`
	// Date is what the clock shows: "real", "commit" for the day of the commit
	// of the snapshot, or a day such as 2026-12-18.
	Date string `yaml:"date" json:"date"`
	// Env must hold no secret: the code can read it.
	Env map[string]string `yaml:"env" json:"env,omitempty"`

	// Install gets the dependencies. It is the only step that may need the
	// package mirror.
	Install []string `yaml:"install" json:"install"`
	// Keep are the directories in the checkout that Install fills. The home
	// directory, where package managers have their caches, is always kept.
	Keep  []string `yaml:"keep" json:"keep,omitempty"`
	Build []string `yaml:"build" json:"build"`
	Lint  []string `yaml:"lint" json:"lint"`
	Tests []Tests  `yaml:"tests" json:"tests"`
	// TestFiles are the tests and what only they use, with patterns as in
	// definitions/protected-paths/common.txt. The gates exchange these files
	// between two versions, to run old tests on new code and the reverse.
	TestFiles []string `yaml:"test_files" json:"test_files"`

	// RequiredChecks are those that the git host demands before a merge, by name, each
	// with what it checks and the commands above do not, in words for a person. No
	// program can compare the two. One that is missing here counts as not covered.
	RequiredChecks map[string][]string `yaml:"required_checks" json:"required_checks,omitempty"`
	// Harmless are findings in the git history that the owner of tada has looked at.
	Harmless []Finding `yaml:"harmless" json:"harmless,omitempty"`

	Services []Service `yaml:"services" json:"services,omitempty"`
	Limits   Limits    `yaml:"limits" json:"limits"`
	// Rounds is how often a report runs everything. Flaky tests show only in two
	// or more; heavy tests should run once.
	Rounds int `yaml:"rounds" json:"rounds"`
	// TimeoutMinutes is the limit for each command.
	TimeoutMinutes int `yaml:"timeout_minutes" json:"timeout_minutes"`
}

// Tests is a command that runs tests and writes the result of each one to
// $RESULTS: a file, or a directory that the command makes, with a report for each
// part. There, every file with the ending of the format counts as a report.
type Tests struct {
	Run     string `yaml:"run" json:"run"`
	Results Format `yaml:"results" json:"results"`
}

// Finding is a place in the git history where gitleaks sees a secret. All of it must
// fit, so it covers one line of one commit, which nobody can change any more.
type Finding struct {
	Rule   string `yaml:"rule" json:"rule"`
	File   string `yaml:"file" json:"file"`
	Line   int    `yaml:"line" json:"line"`
	Commit string `yaml:"commit" json:"commit"` // in full
	Why    string `yaml:"why" json:"why"`       // it is harmless
}

func (f Finding) String() string {
	return fmt.Sprintf("%s in %s, line %d, commit %.12s", f.Rule, f.File, f.Line, f.Commit)
}

// Service runs next to the code, such as a database for the tests.
type Service struct {
	Name  string            `yaml:"name" json:"name"`
	Image string            `yaml:"image" json:"image"` // with a digest
	Port  int               `yaml:"port" json:"port"`   // answers when the service is ready
	User  int               `yaml:"user" json:"user"`
	Env   map[string]string `yaml:"env" json:"env,omitempty"`
	// Writable are directories and their sizes in MB.
	Writable map[string]int64 `yaml:"writable" json:"writable,omitempty"`
	Limits   Limits           `yaml:"limits" json:"limits"`
}

// Limits of the checkout, or of a service. Files in memory count on top, see
// internal/sandbox/README.md.
type Limits struct {
	CPU       float64 `yaml:"cpu" json:"cpu"`
	MemoryMB  int64   `yaml:"memory_mb" json:"memory_mb"`
	Processes int     `yaml:"processes" json:"processes"`
	DiskMB    int64   `yaml:"disk_mb" json:"disk_mb,omitempty"` // of /workspace; not for a service
}

const fixturePrefix = "fixture:"

var (
	keepPattern   = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
	digestPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9./_:-]*@sha256:[0-9a-f]{64}$`)
)

// Names of all specifications.
func Names() []string {
	files, err := fs.Glob(environments.Files, "*.yaml")
	if err != nil {
		panic(err) // the pattern is constant
	}
	for i, file := range files {
		files[i] = strings.TrimSuffix(file, ".yaml")
	}
	return files
}

// Load returns the specification that was reviewed with this binary.
func Load(name string) (Specification, error) {
	if !slices.Contains(Names(), name) {
		return Specification{}, fmt.Errorf("no environment with the name %q; there are: %s", name, strings.Join(Names(), ", "))
	}
	content, err := environments.Files.ReadFile(name + ".yaml")
	if err != nil {
		return Specification{}, err
	}
	return parse(name, content)
}

func parse(name string, content []byte) (Specification, error) {
	spec := Specification{Name: name}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&spec); err != nil {
		return Specification{}, fmt.Errorf("environment %s: %w", name, err)
	}
	if err := errors.Join(spec.checkToolchains(), spec.check()); err != nil {
		return Specification{}, fmt.Errorf("environment %s: %w", name, err)
	}
	return spec, nil
}

func (s Specification) check() error {
	if err := sandbox.CheckName(s.Name); err != nil {
		return err
	}
	if !strings.HasPrefix(s.Repository, "https://") && !strings.HasPrefix(s.Repository, fixturePrefix) {
		return fmt.Errorf("repository %q: want an https address, or %s<name>", s.Repository, fixturePrefix)
	}
	if err := s.checkHost(); err != nil {
		return err
	}
	if s.Date != "real" && s.Date != "commit" {
		if _, err := time.Parse(time.DateOnly, s.Date); err != nil {
			return fmt.Errorf("date %q: want real, commit or a day such as 2026-12-18", s.Date)
		}
	}
	if len(s.Install) == 0 || len(s.Build) == 0 || len(s.Lint) == 0 || len(s.Tests) == 0 {
		return errors.New("commands to install, build, lint and test are required")
	}
	for _, dir := range s.Keep {
		if !keepPattern.MatchString(dir) || path.Clean(dir) != dir || slices.Contains(strings.Split(dir, "/"), "..") || dir == ".git" {
			return fmt.Errorf("keep %q: want a directory in the checkout", dir)
		}
	}
	if len(s.TestFiles) == 0 || slices.Contains(s.TestFiles, "") {
		return errors.New("test_files is required")
	}
	for _, tests := range s.Tests {
		if !strings.Contains(tests.Run, "$RESULTS") {
			return fmt.Errorf("tests %q must write to $RESULTS", tests.Run)
		}
		if known := formats(languages.All); known[tests.Results] == nil {
			return fmt.Errorf("tests %q: results must be one of %s", tests.Run, slices.Sorted(maps.Keys(known)))
		}
	}
	for name, missing := range s.RequiredChecks {
		if !oneLine(name) || slices.ContainsFunc(missing, func(text string) bool { return !oneLine(text) }) {
			return fmt.Errorf("required_checks %q: want one line of text for each thing that is not covered, or an empty list", name)
		}
	}
	for _, f := range s.Harmless {
		if f.Rule == "" || f.File == "" || f.Line < 1 || !commitPattern.MatchString(f.Commit) || !oneLine(f.Why) {
			return fmt.Errorf("harmless %q: want rule, file, line, the whole commit and why", f)
		}
	}
	for _, service := range s.Services {
		if !digestPattern.MatchString(service.Image) {
			return fmt.Errorf("service %s: the image needs a digest", service.Name)
		}
		if service.Port < 1 || service.Port > 65535 || service.Limits.DiskMB != 0 {
			return fmt.Errorf("service %s: a port is required, and its disk space is in writable", service.Name)
		}
	}
	if s.Rounds < 1 {
		return errors.New("rounds is required")
	}
	if s.Limits.DiskMB < 1 || s.TimeoutMinutes < 1 {
		return errors.New("disk_mb and timeout_minutes are required")
	}
	// The sandbox has rules of its own, for names, variables and limits.
	return Snapshot{Specification: s, Image: "sha256:x"}.Sandbox(time.Hour, false).Check()
}

func oneLine(text string) bool {
	return strings.TrimSpace(text) != "" && !strings.ContainsAny(text, "\r\n`")
}

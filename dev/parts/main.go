// Command parts runs the tests of one package in several parts at the same
// time, each with a throwaway stack of its own, because the tests of one stack
// change the same repository and limits. `make bugfix-test` and `make
// gates-test` use it.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const usage = `usage: parts <number> <check> <tags> <skip> <package> <command...>

  Divides the tests of the package that do not match skip into parts of about
  the same time, and starts the command once for each part, with a pattern for
  go test -run in $TEST_RUN. The command must run go test -v.`

// patternVariable tells the command which tests to run. It is not RUN, because
// make would expand the dollar sign in it.
const patternVariable = "TEST_RUN"

func main() {
	if len(os.Args) < 7 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if err := run(ctx, os.Stdout, os.Args[1], os.Args[2], os.Args[3], os.Args[4], os.Args[5], os.Args[6:]); err != nil {
		fmt.Fprintln(os.Stderr, "parts:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer, number, check, tags, skip, pkg string, command []string) error {
	n, err := strconv.Atoi(number)
	if err != nil || n < 1 {
		return fmt.Errorf("the number of parts is %q", number)
	}
	tests, err := list(ctx, tags, skip, pkg)
	if err != nil {
		return err
	}
	parts := divide(tests, durations(check), n)
	return start(ctx, out, parts, command)
}

var testName = regexp.MustCompile(`^(Test|Example|Fuzz)\S*$`)

// list asks go test for the names of the tests, and compiles them for all parts.
func list(ctx context.Context, tags, skip, pkg string) ([]string, error) {
	skipped, err := regexp.Compile(skip)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, cmp.Or(os.Getenv("GO"), "go"), "test", "-tags", tags, "-list", ".", pkg)
	cmd.Stderr = os.Stderr
	listed, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go test -list: %w\n%s", err, listed)
	}
	var names []string
	for name := range strings.Lines(string(listed)) {
		name = strings.TrimSpace(name)
		if testName.MatchString(name) && (skip == "" || !skipped.MatchString(name)) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no tests in %s", pkg)
	}
	return names, nil
}

// durations are the seconds that each test took the last time that it passed in
// this check, from the records of dev/checktimes. Without records, for example on
// another machine, all tests count the same.
func durations(check string) map[string]float64 {
	found := map[string]float64{}
	common, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return found
	}
	f, err := os.Open(filepath.Join(strings.TrimSpace(string(common)), "tada-check-times", "runs.jsonl"))
	if err != nil {
		return found
	}
	defer func() { _ = f.Close() }()
	read(f, check, found)
	return found
}

func read(records io.Reader, check string, found map[string]float64) {
	lines := bufio.NewScanner(records)
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		var one struct {
			Check string
			Tests []struct {
				Name    string
				Seconds float64
				Failed  bool
			}
		}
		if json.Unmarshal(lines.Bytes(), &one) != nil || one.Check != check {
			continue
		}
		for _, test := range one.Tests {
			if !test.Failed && !strings.Contains(test.Name, "/") {
				found[test.Name] = test.Seconds
			}
		}
	}
}

// divide gives each test, the longest first, to the part that has the least to
// do. A test that nobody has timed counts as the median of the others.
func divide(tests []string, seconds map[string]float64, n int) [][]string {
	var known []float64
	for _, name := range tests {
		if s, ok := seconds[name]; ok {
			known = append(known, s)
		}
	}
	slices.Sort(known)
	unknown := 1.0
	if len(known) > 0 {
		unknown = known[len(known)/2]
	}
	length := func(name string) float64 {
		if s, ok := seconds[name]; ok {
			return s
		}
		return unknown
	}
	sorted := slices.Clone(tests)
	slices.SortStableFunc(sorted, func(a, b string) int { return cmp.Compare(length(b), length(a)) })
	parts := make([][]string, min(n, len(tests)))
	total := make([]float64, len(parts))
	for _, name := range sorted {
		least := 0
		for i := range parts {
			if total[i] < total[least] || total[i] == total[least] && len(parts[i]) < len(parts[least]) {
				least = i
			}
		}
		parts[least] = append(parts[least], name)
		total[least] += length(name)
	}
	return parts
}

func pattern(tests []string) string { return "^(" + strings.Join(tests, "|") + ")$" }

// start runs the parts. Their output comes as one block for each part when it
// ends, because lines of several parts together cannot be read. Until then, one
// line says how each test went.
func start(ctx context.Context, out io.Writer, parts [][]string, command []string) error {
	var mu sync.Mutex
	say := func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		_, _ = fmt.Fprintf(out, format+"\n", args...)
	}
	results := make([]error, len(parts))
	waited := make([]int, len(parts))
	var all sync.WaitGroup
	for i, tests := range parts {
		name := fmt.Sprintf("part %d of %d", i+1, len(parts))
		say("%s: %s", name, strings.Join(tests, ", "))
		all.Go(func() {
			began := time.Now()
			w := &watcher{say: func(text string) { say("%s: %s", name, text) }, ran: map[string]bool{}}
			cmd := exec.CommandContext(ctx, command[0], command[1:]...)
			cmd.Env = append(os.Environ(), patternVariable+"="+pattern(tests))
			cmd.Stdout, cmd.Stderr = w, w // the same, so that os/exec does not write twice at once
			cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
			err := cmd.Run()
			// A part that ends well without a test would look like a pass.
			var missing []string
			for _, test := range tests {
				if !w.ran[test] {
					missing = append(missing, test)
				}
			}
			if len(missing) > 0 {
				err = errors.Join(err, fmt.Errorf("did not end: %s", strings.Join(missing, ", ")))
			}
			if err != nil {
				results[i] = fmt.Errorf("%s: %w", name, err)
			}
			waited[i] = w.waited
			say("\n== %s, %s:\n%s== end of %s", name, time.Since(began).Round(time.Second), w.block.String(), name)
		})
	}
	all.Wait()
	// Only the time in which no part could work was lost by waiting.
	if least := slices.Min(waited); least > 0 {
		say("Waited %d s for a place for a test suite", least) // dev/checktimes reads this
	}
	return errors.Join(results...)
}

var (
	resultLine = regexp.MustCompile(`^--- (PASS|FAIL|SKIP): (\S+) \((\S+)\)$`)
	waitedLine = regexp.MustCompile(`^Waited (\d+) s for a place for a test suite$`) // dev/lock.sh
)

// watcher keeps the output of a part and looks for what to say at once.
type watcher struct {
	say    func(string)
	ran    map[string]bool // the tests that ended
	waited int
	block  bytes.Buffer
	rest   []byte
}

func (w *watcher) Write(b []byte) (int, error) {
	w.rest = append(w.rest, b...)
	for {
		line, after, complete := bytes.Cut(w.rest, []byte("\n"))
		if !complete {
			return len(b), nil
		}
		w.line(string(line))
		w.rest = after
	}
}

func (w *watcher) line(line string) {
	if m := waitedLine.FindStringSubmatch(line); m != nil {
		w.waited, _ = strconv.Atoi(m[1])
		w.say("waited " + m[1] + " s for a place")
		return // not in the block: the parts wait at the same time
	}
	if strings.HasPrefix(line, "Waiting for a place") {
		w.say(line)
	}
	if m := resultLine.FindStringSubmatch(line); m != nil {
		w.ran[m[2]] = true
		w.say(m[1] + " " + m[2] + " " + m[3])
	}
	w.block.WriteString(line + "\n")
}

package main

import (
	"bytes"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// measured is what the output of a check says about its time.
type measured struct {
	// WaitSeconds is the time until another worktree released a shared stack.
	WaitSeconds float64 `json:"wait_seconds,omitempty"`
	// TestSeconds is the time in which Go tests ran, counted once when packages
	// ran at the same time. The rest is starting containers, builds and compiling.
	TestSeconds float64 `json:"test_seconds,omitempty"`
	Packages    []timed `json:"packages,omitempty"`
	// Tests have their subtests too, whose time is also in that of the test.
	Tests []timed `json:"tests,omitempty"`
	// Steps are the parts of pilot-test, which is a script.
	Steps []timed `json:"steps,omitempty"`
}

type timed struct {
	Name    string  `json:"name"`
	Package string  `json:"package,omitempty"`
	Seconds float64 `json:"seconds"`
	Failed  bool    `json:"failed,omitempty"`
	Cached  bool    `json:"cached,omitempty"`
}

var (
	// Only packages of tada: the gates also run the tests of a fixture.
	packageLine = regexp.MustCompile(`^(ok  |FAIL)\t(tada(?:/\S*)?)\t(?:([\d.]+)s|(\(cached\)))`)
	testLine    = regexp.MustCompile(`^((?:    )*)--- (PASS|FAIL): (\S+) \(([\d.]+)s\)$`)
	stepLine    = regexp.MustCompile(`^== (.+) \((\d+) s\)$`)                                                           // step in deploy/pilot/test/run.sh
	waitLine    = regexp.MustCompile(`^Waited (\d+) s for (?:the \S+ stack|a place for a (?:test suite|quick check))$`) // dev/lock.sh
)

type interval struct{ from, to time.Time }

// parser reads the output of a check line by line, while it runs.
type parser struct {
	mu      sync.Mutex
	now     func() time.Time
	found   measured
	open    int // the first test whose package is not known yet
	ran     []interval
	stepped []float64 // when each step started, in seconds after the script
}

func (p *parser) line(line string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	line = strings.TrimSuffix(line, "\r")
	seconds := func(s string) float64 { n, _ := strconv.ParseFloat(s, 64); return n }
	if m := testLine.FindStringSubmatch(line); m != nil {
		// Output that a test quotes has the wrong indent for its name.
		if len(m[1])/4 <= strings.Count(m[3], "/") && (m[1] == "") == !strings.Contains(m[3], "/") {
			p.found.Tests = append(p.found.Tests, timed{Name: m[3], Seconds: seconds(m[4]), Failed: m[2] == "FAIL"})
		}
	} else if m := packageLine.FindStringSubmatch(line); m != nil {
		one := timed{Name: m[2], Seconds: seconds(m[3]), Failed: m[1] == "FAIL", Cached: m[4] != ""}
		p.found.Packages = append(p.found.Packages, one)
		for i := p.open; i < len(p.found.Tests); i++ {
			p.found.Tests[i].Package = one.Name
		}
		p.open = len(p.found.Tests)
		if !one.Cached {
			end := p.now()
			p.ran = append(p.ran, interval{end.Add(-time.Duration(one.Seconds * float64(time.Second))), end})
		}
	} else if m := stepLine.FindStringSubmatch(line); m != nil {
		p.found.Steps = append(p.found.Steps, timed{Name: m[1]})
		p.stepped = append(p.stepped, seconds(m[2]))
	} else if m := waitLine.FindStringSubmatch(line); m != nil {
		p.found.WaitSeconds += seconds(m[1])
	}
}

// result returns what was found in a check that took total seconds.
func (p *parser) result(total float64) measured {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.found.Steps {
		end := total
		if i+1 < len(p.stepped) {
			end = p.stepped[i+1]
		}
		p.found.Steps[i].Seconds = max(0, end-p.stepped[i])
	}
	p.found.TestSeconds = min(union(p.ran).Seconds(), total)
	return p.found
}

// union is the time that at least one interval covers.
func union(all []interval) (sum time.Duration) {
	slices.SortFunc(all, func(a, b interval) int { return a.from.Compare(b.from) })
	var end time.Time
	for _, one := range all {
		if one.from.Before(end) {
			one.from = end
		}
		if one.to.After(one.from) {
			sum += one.to.Sub(one.from)
			end = one.to
		}
	}
	return sum
}

// maxLine is more than any line that the parser looks for.
const maxLine = 4096

// tee passes output on at once and unchanged, and gives its lines to parse.
type tee struct {
	to    io.Writer
	parse func(line string)
	rest  []byte
}

func (t *tee) Write(b []byte) (int, error) {
	n, err := t.to.Write(b)
	if t.parse == nil {
		return n, err
	}
	for data := b[:n]; len(data) > 0; {
		part, after, complete := bytes.Cut(data, []byte("\n"))
		if len(t.rest) <= maxLine {
			t.rest = append(t.rest, part[:min(len(part), maxLine+1)]...)
		}
		if !complete {
			break
		}
		if len(t.rest) <= maxLine {
			t.parse(string(t.rest))
		}
		t.rest, data = t.rest[:0], after
	}
	return n, err
}

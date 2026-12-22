package main

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"time"
)

func report(w io.Writer, task, since string) error {
	name, err := file(".")
	if err != nil {
		return err
	}
	records, err := load(name)
	if err != nil {
		return err
	}
	if records, err = only(records, task, since); err != nil {
		return err
	}
	if len(records) == 0 {
		_, err := fmt.Fprintf(w, "No checks are recorded for this in %s.\n", name)
		return err
	}
	write(w, records)
	_, err = fmt.Fprintf(w, "\nThe records, one line of JSON each: %s\n", name)
	return err
}

func only(records []record, task, since string) ([]record, error) {
	var from time.Time
	if since != "" {
		var err error
		if from, err = time.ParseInLocation(time.DateOnly, since, time.Local); err != nil {
			return nil, fmt.Errorf("SINCE: %w", err)
		}
	}
	number := func(task string) string { return strings.TrimPrefix(strings.ToUpper(task), "TASK-") }
	return slices.DeleteFunc(records, func(r record) bool {
		return r.Start.Before(from) || task != "" && number(r.Task) != number(task)
	}), nil
}

// sum is a line of one of the tables.
type sum struct {
	name                                  string
	runs, checks, byHand, failed, repeats int
	total, wait, tests, rest              float64
	live                                  bool
	each                                  []float64
}

func (s *sum) add(seconds float64) {
	s.runs++
	s.total += seconds
	s.each = append(s.each, seconds)
}

// percentile returns the value that part of the runs do not exceed.
func (s *sum) percentile(part float64) float64 {
	slices.Sort(s.each)
	return s.each[int(part*float64(len(s.each)-1)+0.5)]
}

type sums map[string]*sum

func (s sums) of(name string) *sum {
	if s[name] == nil {
		s[name] = &sum{name: name}
	}
	return s[name]
}

func (s sums) sorted() []*sum {
	return slices.SortedFunc(maps.Values(s), func(a, b *sum) int {
		return cmp.Or(cmp.Compare(b.total, a.total), strings.Compare(a.name, b.name))
	})
}

// byTask counts time once: that of a check inside a make check is in the
// record of the make check, if there is one.
func byTask(records []record) sums {
	known := map[string]bool{}
	for _, r := range records {
		known[r.ID] = true
	}
	tasks := sums{}
	for _, r := range records {
		s := tasks.of(r.Task)
		s.wait += r.WaitSeconds
		switch {
		case containers[r.Check]:
			s.checks++
		case r.Parent == "":
			s.byHand++
		}
		if !containers[r.Check] && r.Result != passed {
			s.failed++
		}
		if !known[r.Parent] {
			s.add(r.Seconds)
		}
	}
	return tasks
}

// byCheck returns the checks themselves, and what make check takes besides them.
func byCheck(records []record) (checks sums, besides float64) {
	inside := map[string]float64{}
	for _, r := range records {
		inside[r.Parent] += r.Seconds
	}
	checks = sums{}
	before := map[string]bool{}
	ordered := slices.SortedStableFunc(slices.Values(records), func(a, b record) int { return a.Start.Compare(b.Start) })
	for _, r := range ordered {
		if containers[r.Check] {
			besides += max(0, r.Seconds-inside[r.ID])
			continue
		}
		s := checks.of(r.Check)
		s.add(r.Seconds)
		if r.Result != passed {
			s.failed++
		}
		if r.Source == live {
			s.live = true
			s.wait += r.WaitSeconds
			s.tests += r.TestSeconds
			s.rest += max(0, r.Seconds-r.WaitSeconds-r.TestSeconds)
		}
		if r.Commit != "" && !r.Dirty {
			key := fmt.Sprint(r.Check, r.Args, r.Commit)
			if before[key] {
				s.repeats++
			}
			before[key] = before[key] || r.Result == passed
		}
	}
	return checks, besides
}

// byTest returns the tests without their subtests, and the steps of scripts.
// Go does not count parallel subtests in the time of their test, so a test
// takes at least as long as its slowest subtest.
func byTest(records []record) sums {
	tests := sums{}
	for _, r := range records {
		longest := map[string]float64{}
		for _, one := range r.Tests {
			name, _, _ := strings.Cut(one.Name, "/")
			longest[one.Package+" "+name] = max(longest[one.Package+" "+name], one.Seconds)
		}
		add := func(name string, seconds float64, bad bool) {
			s := tests.of(r.Check + "\t" + name)
			s.add(seconds)
			if bad {
				s.failed++
			}
		}
		for _, one := range r.Tests {
			if !strings.Contains(one.Name, "/") {
				add(one.Name, longest[one.Package+" "+one.Name], one.Failed)
			}
		}
		for _, one := range r.Steps {
			add(one.Name, one.Seconds, false)
		}
	}
	return tests
}

const slowest = 20

func write(w io.Writer, records []record) {
	imported := 0
	for _, r := range records {
		if r.Source != live {
			imported++
		}
	}
	first := slices.MinFunc(records, func(a, b record) int { return a.Start.Compare(b.Start) })
	pf(w, "%d records since %s", len(records), first.Start.Local().Format(time.DateOnly))
	if imported > 0 {
		pf(w, ", %d of them imported from transcripts, which are not split into waiting, tests and the rest", imported)
	}
	pf(w, ".\n\n")

	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	pf(table, "TASK\tTOTAL\tMAKE CHECK\tBY HAND\tNOT PASSED\tWAITING\n")
	for _, s := range byTask(records).sorted() {
		pf(table, "%s\t%s\t%d\t%d\t%d\t%s\n", s.name, short(s.total), s.checks, s.byHand, s.failed, short(s.wait))
	}
	_ = table.Flush()

	pf(w, "\n")
	checks, besides := byCheck(records)
	pf(table, "CHECK\tTOTAL\tRUNS\tNOT PASSED\tREPEATED\tMEDIAN\tP90\tWAITING\tTESTS\tREST\n")
	for _, s := range checks.sorted() {
		split := "-\t-\t-"
		if s.live {
			split = short(s.wait) + "\t" + short(s.tests) + "\t" + short(s.rest)
		}
		pf(table, "%s\t%s\t%d\t%d\t%d\t%s\t%s\t%s\n", s.name, short(s.total), s.runs, s.failed, s.repeats,
			short(s.percentile(0.5)), short(s.percentile(0.9)), split)
	}
	_ = table.Flush()
	pf(w, "make check itself, besides its checks: %s\n", short(besides))
	pf(w, "REPEATED: the same check had already passed on the same commit.\n")

	tests := byTest(records).sorted()
	if len(tests) == 0 {
		return
	}
	pf(w, "\n")
	pf(table, "CHECK\tSLOWEST TESTS AND STEPS\tTOTAL\tRUNS\tNOT PASSED\tMEDIAN\n")
	for _, s := range tests[:min(slowest, len(tests))] {
		pf(table, "%s\t%s\t%d\t%d\t%s\n", s.name, short(s.total), s.runs, s.failed, short(s.percentile(0.5)))
	}
	_ = table.Flush()
}

// pf ignores errors: nothing helps when the terminal is gone.
func pf(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }

func short(seconds float64) string {
	d := time.Duration(seconds * float64(time.Second)).Round(time.Second)
	if d >= time.Hour {
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	if d >= time.Minute {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%ds", int(d.Seconds()))
}

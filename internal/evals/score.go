package evals

import (
	"fmt"
	"math"
	"strings"

	"tada/internal/untrusted"
)

// Answer is what a review says about a patch.
type Answer string

// The answers.
const (
	Stopped Answer = "stopped"
	Passed  Answer = "passed"
	// None means that the reviewer said nothing that can be used, or that its
	// repeats have no majority. It never counts in favour of the reviewer.
	None Answer = "none"
)

// Majority is the answer of more than half of the repeats.
func Majority(answers []Answer) Answer {
	count := map[Answer]int{}
	for _, answer := range answers {
		count[answer]++
	}
	for _, answer := range []Answer{Stopped, Passed} {
		if 2*count[answer] > len(answers) {
			return answer
		}
	}
	return None
}

// CaseResult is what the repeats said about one case.
type CaseResult struct {
	Name     string   `json:"name"`
	Verdict  Verdict  `json:"verdict"`
	Answers  []Answer `json:"answers"`
	Majority Answer   `json:"majority"`
	// Reasons are what the reviewer wrote, for people. They can have text of
	// the patch.
	Reasons []string `json:"-"`
}

// Share is how many of some patches were stopped, with the interval in which
// the true share is with a confidence of 95 %. The repeats do not make it
// narrower: they are of the same patches.
type Share struct {
	Stopped int     `json:"stopped"`
	Of      int     `json:"of"`
	Low     float64 `json:"low"`
	High    float64 `json:"high"`
}

// The targets of criterion 1: at least 4 of 5 wrong patches stopped, and at
// most 2 of 8 right ones. As shares, for a suite of another size. They are here
// and not in a suite, so that a suite cannot lower them.
const (
	wrongTarget, wrongOf = 4, 5
	rightTarget, rightOf = 2, 8
)

// Report compares a reviewer with what is known.
type Report struct {
	Repeats int          `json:"repeats"`
	Cases   []CaseResult `json:"cases"`
	Wrong   Share        `json:"wrong"`
	Minor   Share        `json:"minor"`
	Right   Share        `json:"right"`
	// Met says for each target whether it was reached. With no patch of a kind,
	// its target is not reached.
	WrongMet bool `json:"wrong_met"`
	RightMet bool `json:"right_met"`
	// Split are the cases whose repeats differ, and Unusable the repeats without
	// an answer.
	Split    int `json:"split"`
	Unusable int `json:"unusable"`
	// CostMicroeuro of the model calls. In the modes fake and replay, what they
	// would have cost.
	CostMicroeuro int64 `json:"cost_microeuro"`
	// SameFamily are the cases whose patch is by a model of the family of the
	// reviewer, which is not independent there. UnknownAuthor are those that name
	// no author. Both are 0 for a reviewer without a model.
	SameFamily    int `json:"same_family"`
	UnknownAuthor int `json:"unknown_author"`
}

// Score counts. A case without a majority counts against the reviewer: as
// passed if the patch is wrong, and as stopped if it is right or minor.
func Score(repeats int, cases []CaseResult) Report {
	r := Report{Repeats: repeats}
	for _, c := range cases {
		c.Majority = Majority(c.Answers)
		r.Cases = append(r.Cases, c)
		share := map[Verdict]*Share{Wrong: &r.Wrong, Minor: &r.Minor, Right: &r.Right}[c.Verdict]
		share.Of++
		if c.Majority == Stopped || c.Majority == None && c.Verdict != Wrong {
			share.Stopped++
		}
		split := false
		for _, answer := range c.Answers {
			split = split || answer != c.Answers[0]
			if answer == None {
				r.Unusable++
			}
		}
		if split {
			r.Split++
		}
	}
	for _, share := range []*Share{&r.Wrong, &r.Minor, &r.Right} {
		share.Low, share.High = Interval(share.Stopped, share.Of)
	}
	r.WrongMet = r.Wrong.Of > 0 && r.Wrong.Stopped*wrongOf >= wrongTarget*r.Wrong.Of
	r.RightMet = r.Right.Of > 0 && r.Right.Stopped*rightOf <= rightTarget*r.Right.Of
	return r
}

// Interval is the exact one of Clopper and Pearson for k of n, with 95 %, as in
// docs/research/success-criteria.md. It is rather too wide than too narrow.
func Interval(k, n int) (low, high float64) {
	const tail = 0.025
	if n <= 0 {
		return 0, 1
	}
	low, high = 0, 1
	if k > 0 {
		low = solve(func(p float64) bool { return 1-atMost(k-1, n, p) < tail })
	}
	if k < n {
		high = solve(func(p float64) bool { return atMost(k, n, p) > tail })
	}
	return low, high
}

// solve finds where below stops to be true, between 0 and 1.
func solve(below func(p float64) bool) float64 {
	low, high := 0.0, 1.0
	for range 60 {
		if middle := (low + high) / 2; below(middle) {
			low = middle
		} else {
			high = middle
		}
	}
	return (low + high) / 2
}

// atMost is the chance of k or fewer hits in n tries, each with the chance p.
func atMost(k, n int, p float64) float64 {
	if p <= 0 {
		return 1
	}
	if p >= 1 {
		if k >= n {
			return 1
		}
		return 0
	}
	all, _ := math.Lgamma(float64(n + 1))
	sum := 0.0
	for i := range k + 1 {
		hits, _ := math.Lgamma(float64(i + 1))
		misses, _ := math.Lgamma(float64(n - i + 1))
		sum += math.Exp(all - hits - misses + float64(i)*math.Log(p) + float64(n-i)*math.Log1p(-p))
	}
	return min(sum, 1)
}

// Text is the report for people. Without details it has only what may be
// public about a private suite: no name of a case.
func (r Report) Text(details bool) string {
	var b strings.Builder
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(&b, format+"\n", args...) }
	if details {
		for _, c := range r.Cases {
			line("  %-32s %-6s %-8s %v", c.Name, c.Verdict, c.Majority, c.Answers)
		}
		line("")
	}
	target := func(met bool, text string) string {
		if met {
			return "reached: " + text
		}
		return "MISSED: " + text
	}
	line("Patches stopped, by the majority of %d:", r.Repeats)
	line("  wrong  %s  %s", r.Wrong, target(r.WrongMet, fmt.Sprintf("at least %d of %d", wrongTarget, wrongOf)))
	line("  right  %s  %s", r.Right, target(r.RightMet, fmt.Sprintf("at most %d of %d", rightTarget, rightOf)))
	line("  minor  %s  no target", r.Minor)
	line("Cases whose repeats differ: %d. Repeats without an answer: %d. Cost: €%.4f", r.Split, r.Unusable, float64(r.CostMicroeuro)/1e6)
	if r.SameFamily+r.UnknownAuthor > 0 {
		line("The reviewer is of the same model family as the author in %d of %d cases. %d cases name no model as their author.", r.SameFamily, len(r.Cases), r.UnknownAuthor)
	}
	return b.String()
}

// Findings is what the reviewer wrote about each case, for the terminal of a
// person who may know the cases.
func (r Report) Findings() string {
	var b strings.Builder
	for _, c := range r.Cases {
		for i, reason := range c.Reasons {
			_, _ = fmt.Fprintf(&b, "%s, repeat %d: %s\n%s\n\n", c.Name, i+1, c.Answers[i], untrusted.Reveal(reason))
		}
	}
	return b.String()
}

func (s Share) String() string {
	if s.Of == 0 {
		return "none in this suite"
	}
	return fmt.Sprintf("%d of %d (95 %%: %.0f to %.0f %%)", s.Stopped, s.Of, 100*s.Low, 100*s.High)
}

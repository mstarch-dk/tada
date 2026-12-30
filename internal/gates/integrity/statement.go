package integrity

import (
	"maps"
	"slices"

	"tada/internal/language/code"
)

// maxSteps limits the comparison of one unit. Without it, two long texts would
// take hours. A unit over it counts as changed.
const maxSteps = 5_000_000

type comparison struct {
	known map[string]bool // words of the old text
	steps int
}

// extends says whether a unit has everything that the old one had, and nothing
// between that could weaken it.
func extends(old, now *code.Unit) bool {
	c := comparison{known: maps.Clone(old.Words)}
	maps.Copy(c.known, old.Also)
	last := old.Open
	for word := range code.Later {
		last = last && !old.Words[word]
	}
	if !slices.Equal(old.Text.Tokens, now.Text.Tokens) || len(old.Text.Blocks) != len(now.Text.Blocks) {
		return false
	}
	for i := range old.Text.Blocks {
		if !c.extends(old.Text.Blocks[i], now.Text.Blocks[i], last && i == len(old.Text.Blocks)-1) {
			return false
		}
	}
	return true
}

// extends says whether the old statements are all in the new ones, in order.
func (c *comparison) extends(old, now []code.Statement, last bool) bool {
	for len(old) > 0 && len(now) > 0 && c.equal(old[0], now[0]) {
		old, now = old[1:], now[1:]
	}
	if len(old) == 0 && len(now) == 0 {
		return true
	}
	// good[j]: old[i:] is in now[j:].
	good := make([]bool, len(now)+1)
	good[len(now)] = true
	for j := len(now) - 1; j >= 0; j-- {
		good[j] = good[j+1] && (c.harmless(now[j]) || last && !code.Mentions(now[j], code.Stops))
	}
	for _, o := range slices.Backward(old) {
		next := make([]bool, len(now)+1)
		for j := len(now) - 1; j >= 0; j-- {
			if c.steps++; c.steps > maxSteps {
				return false
			}
			next[j] = good[j+1] && c.matches(o, now[j]) || next[j+1] && c.harmless(now[j])
		}
		good = next
	}
	return good[0]
}

func (c *comparison) matches(old, now code.Statement) bool {
	c.steps += len(old.Tokens) / 8
	if len(old.Blocks) != len(now.Blocks) || !slices.Equal(old.Tokens, now.Tokens) {
		return false
	}
	for i := range old.Blocks {
		if !c.extends(old.Blocks[i], now.Blocks[i], false) {
			return false
		}
	}
	return true
}

func (c *comparison) equal(old, now code.Statement) bool {
	return slices.Equal(old.Tokens, now.Tokens) && slices.EqualFunc(old.Blocks, now.Blocks, func(a, b []code.Statement) bool {
		return slices.EqualFunc(a, b, c.equal)
	})
}

func (c *comparison) harmless(s code.Statement) bool {
	return s.Adds && !code.Mentions(s, code.Stops) && !code.Mentions(s, code.Replaces) &&
		!slices.ContainsFunc(s.Binds, func(name string) bool { return c.known[name] })
}

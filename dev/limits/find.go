package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// mostFound limits are shown for one search.
const mostFound = 10

// near limits on each side of a path are shown. The page has all of them.
const near = 3

// find returns the limits for a text that a person sees: first those whose
// message it is, then those that have all its words.
func (l *list) find(text string) (found []limit) {
	text = squeeze(text)
	add := func(ids ...string) {
		for _, id := range ids {
			if x := l.limit(id); x != nil && !slices.ContainsFunc(found, func(y limit) bool { return y.ID == id }) {
				found = append(found, *x)
			}
		}
	}
	// The longest message first, because a short one is a part of many texts.
	messages := slices.DeleteFunc(slices.Clone(l.Limits), func(x limit) bool { return x.Message == "" })
	slices.SortStableFunc(messages, func(x, y limit) int { return cmp.Compare(len(y.Message), len(x.Message)) })
	longest := 0
	for _, x := range messages {
		if len(x.Message) < longest/2 {
			break // such as "is too large" within a longer one
		}
		// Both can be the shorter one: the text of a log has more, and a person may
		// type a part.
		if regexp.MustCompile("(?i)"+pattern(x.Message).String()).MatchString(text) || strings.Contains(strings.ToLower(x.Message), strings.ToLower(text)) {
			add(x.ID)
			longest = max(longest, len(x.Message))
		}
	}
	if len(found) > 0 {
		return found
	}
	words := strings.Fields(strings.ToLower(text))
	hasAll := func(in ...string) bool {
		all := strings.ToLower(strings.Join(in, " "))
		return !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(all, word) })
	}
	for _, s := range l.Symptoms {
		if hasAll(s.What) {
			add(s.Limits...)
		}
	}
	for _, x := range l.Limits {
		if hasAll(x.ID, x.What, x.Value, x.Message, x.Seen, x.Note, l.part(x.By)) {
			add(x.ID)
		}
	}
	return found
}

// answer is what the command prints for a search.
func (l *list) answer(text string) string {
	if strings.TrimSpace(text) == "" {
		return "Say what you see: make limits-find TEXT=\"no progress for\"\n"
	}
	found := l.find(text)
	if len(found) == 0 {
		return "No limit has this text. Try fewer words, or the symptoms in " + pageFile + ".\n"
	}
	var b strings.Builder
	for _, x := range found[:min(len(found), mostFound)] {
		l.describe(&b, x)
	}
	if more := len(found) - mostFound; more > 0 {
		fmt.Fprintf(&b, "And %d more. Add a word to find fewer.\n", more)
	}
	return b.String()
}

func (l *list) describe(b *strings.Builder, x limit) {
	line := func(name, text string) {
		if text != "" {
			fmt.Fprintf(b, "  %-10s %s\n", name, squeeze(text))
		}
	}
	fmt.Fprintf(b, "%s: %s\n", x.What, x.Value)
	line("applied by", strings.Trim(l.part(x.By), "`")+", for each "+x.Per)
	line("set", x.Set)
	for _, at := range x.At {
		file, _, _ := strings.Cut(at, ": ")
		line("", file)
	}
	line("in force", x.Show)
	line("reached", x.Effect+". "+x.Note)
	if x.Silent {
		line("look at", "tada shows nothing. "+x.Seen)
	} else {
		line("look at", x.Seen)
	}
	line("why", x.Why)
	line("assumed", x.Assumed)
	for _, p := range l.Paths {
		if !slices.ContainsFunc(p.Steps, func(s step) bool { return slices.Contains(s.Limits, x.ID) }) {
			continue
		}
		var before, after []string
		passed := false
		for _, s := range p.Steps {
			for _, id := range s.Limits {
				switch y := l.limit(id); {
				case id == x.ID:
					passed = true
				case y == nil:
				case passed:
					after = append(after, y.label())
				default:
					before = append(before, y.label())
				}
			}
		}
		fmt.Fprintf(b, "  path       %s\n", p.Title)
		line("  before", strings.Join(before[max(0, len(before)-near):], " | "))
		line("  after", strings.Join(after[:min(near, len(after))], " | "))
		if first := l.limit(p.Effective[0].Limit); first != nil && first.ID == x.ID {
			line("  counts", "this one. "+p.Effective[0].Why)
		} else if first != nil {
			line("  counts", first.label()+". "+p.Effective[0].Why)
		}
	}
	b.WriteString("\n")
}

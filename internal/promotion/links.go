package promotion

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Link is what a signal means for tada.
type Link struct {
	Link      string
	Reason    string
	Promotion uuid.UUID // uuid.Nil: none
}

// Mark is a revert or a blame of a promotion that counts.
type Mark struct {
	At     time.Time
	Signal int64
}

// Links is what links works out.
type Links struct {
	Signals  map[int64]Link
	Reverted map[uuid.UUID]Mark
	Blamed   map[uuid.UUID]Mark
}

// links works out the links of all signals of a repository. tadaRuns are the
// reverted commits that tada did not record, but that say they are a change of
// tada. Only a certain link counts (ADR-0018, rule 1).
func links(promotions []promoted, signals []signal, tadaRuns map[string]string) Links {
	result := Links{Signals: map[int64]Link{}, Reverted: map[uuid.UUID]Mark{}, Blamed: map[uuid.UUID]Mark{}}
	known := index(promotions)
	groups := groupReverts(signals)
	findTargets(groups, known, tadaRuns)
	for _, g := range groups {
		g.link(&result)
	}
	for i := range signals {
		if signals[i].Kind == "blame" {
			known.blame(&signals[i], &result)
		}
	}
	return result
}

// merged finds a promotion by what a signal can name.
type merged struct {
	byCommit map[string]*promoted
	byPull   map[int32]*promoted
}

func index(promotions []promoted) merged {
	known := merged{map[string]*promoted{}, map[int32]*promoted{}}
	for i := range promotions {
		p := &promotions[i]
		known.byPull[p.Number] = p
		for _, c := range p.Commits {
			known.byCommit[c] = p
		}
	}
	return known
}

// before is the promotion with this pull request, if it was merged before then:
// a text can name a later pull request.
func (m merged) before(pull int32, then time.Time) *promoted {
	if p := m.byPull[pull]; p != nil && p.Merged.Before(then) {
		return p
	}
	return nil
}

// group is one revert: the signals that share commits, such as a commit on main
// and the pull request that brought it.
type group struct {
	members    []*signal
	at         time.Time
	promotions []uuid.UUID // reverted exactly
	reverts    []*group    // reverts that this one reverts
	revertedBy []*group
	unsure     string // why a link is not certain
	state      state
}

// state says whether a revert counts, once that is known.
type state int

const (
	unknown state = iota
	working
	counts
	undone
)

// groupReverts makes one group of the reverts that share a commit, also through
// a third one.
func groupReverts(signals []signal) (groups []*group) {
	var reverts []*signal
	for i := range signals {
		if signals[i].Kind == "revert" {
			reverts = append(reverts, &signals[i])
		}
	}
	parent := make([]int, len(reverts))
	for i := range parent {
		parent[i] = i
	}
	root := func(i int) int {
		for parent[i] != i {
			i = parent[i]
		}
		return i
	}
	owner := map[string]int{}
	for i, s := range reverts {
		for _, c := range s.Commits {
			if j, ok := owner[c]; ok {
				parent[root(i)] = root(j)
			} else {
				owner[c] = i
			}
		}
	}
	byRoot := map[int]*group{}
	for i, s := range reverts {
		g := byRoot[root(i)]
		if g == nil {
			g = &group{at: s.At}
			byRoot[root(i)] = g
			groups = append(groups, g)
		}
		g.members = append(g.members, s)
		if s.At.Before(g.at) {
			g.at = s.At
		}
	}
	return groups
}

// findTargets fills in what each revert names: promotions, and other reverts.
func findTargets(groups []*group, known merged, tadaRuns map[string]string) {
	byCommit, byPull := map[string]*group{}, map[int32]*group{}
	for _, g := range groups {
		for _, s := range g.members {
			for _, c := range s.Commits {
				byCommit[c] = g
			}
			if s.Pull != 0 {
				byPull[s.Pull] = g
			}
		}
	}
	for _, g := range groups {
		for _, s := range g.members {
			for _, c := range s.TargetCommits {
				g.addCommit(c, known.byCommit[c], byCommit[c], tadaRuns[c])
			}
			for _, n := range s.TargetPulls {
				g.addPull(s, n, known.before(n, s.At), byPull[n])
			}
		}
	}
	for _, g := range groups {
		for _, other := range g.reverts {
			other.revertedBy = append(other.revertedBy, g)
		}
	}
}

// addCommit adds a commit that git revert named. It is from the promotion p, from
// the revert other, or from a run that tada did not record; each can be missing.
func (g *group) addCommit(commit string, p *promoted, other *group, run string) {
	switch {
	case p != nil:
		g.promotions = append(g.promotions, p.ID)
	case other != nil && other != g:
		g.reverts = append(g.reverts, other)
	case run != "":
		g.doubt("reverts the commit %s, which says that it is the change of tada run %s, but tada did not record its merge", short(commit), run)
	}
}

// addPull adds a pull request that the text of s named. Only the word of an author
// who may write to the repository counts.
func (g *group) addPull(s *signal, pull int32, p *promoted, other *group) {
	if other == g || other != nil && !other.at.Before(s.At) {
		other = nil
	}
	switch {
	case p == nil && other == nil:
	case !s.CanWrite:
		g.doubt("pull request #%d says Reverts #%d, but its author may not write to the repository", s.Pull, pull)
	case p != nil:
		g.promotions = append(g.promotions, p.ID)
	default:
		g.reverts = append(g.reverts, other)
	}
}

// doubt keeps the first reason why a link is not certain.
func (g *group) doubt(format string, args ...any) {
	if g.unsure == "" {
		g.unsure = fmt.Sprintf(format, args...)
	}
}

// active: a revert counts unless a revert of it counts.
func (g *group) active() bool {
	switch g.state {
	case working:
		return false // a loop of texts; it cancels nothing
	case counts, undone:
		return g.state == counts
	}
	g.state = working
	now := counts
	for _, other := range g.revertedBy {
		if other.active() {
			now = undone
		}
	}
	g.state = now
	return now == counts
}

// about is the promotion that a revert is about, also through reverts of reverts.
func (g *group) about(seen map[*group]bool) uuid.UUID {
	if len(g.promotions) > 0 {
		return g.promotions[0]
	}
	seen[g] = true
	for _, other := range g.reverts {
		if seen[other] {
			continue
		}
		if p := other.about(seen); p != uuid.Nil {
			return p
		}
	}
	return uuid.Nil
}

// first is the earliest signal of a revert.
func (g *group) first() *signal {
	first := g.members[0]
	for _, s := range g.members {
		if s.At.Before(first.At) || s.At.Equal(first.At) && s.ID < first.ID {
			first = s
		}
	}
	return first
}

// link gives every signal of a revert the same link, and marks the promotions that
// it reverts.
func (g *group) link(result *Links) {
	promotion := g.about(map[*group]bool{})
	var link Link
	switch {
	case promotion != uuid.Nil && !g.active():
		link = Link{cancelled, "a later revert undid this revert", promotion}
	case len(g.promotions) > 0:
		link = Link{exact, revertsMerged, promotion}
		for _, p := range g.promotions {
			markEarliest(result.Reverted, p, Mark{g.at, g.first().ID})
		}
	case promotion != uuid.Nil:
		link = Link{exact, "reverts a revert of the merged change", promotion}
	case g.unsure != "":
		link = Link{uncertain, g.unsure, uuid.Nil}
	default:
		link = Link{none, "", uuid.Nil}
	}
	for _, s := range g.members {
		result.Signals[s.ID] = link
	}
}

// blame links a pull request that says Caused-by. The first certain link is the
// one to show, but every promotion that it names is marked.
func (m merged) blame(s *signal, result *Links) {
	link := Link{none, "", uuid.Nil}
	for _, n := range s.TargetPulls {
		p := m.before(n, s.At)
		switch {
		case p == nil:
			continue
		case !s.CanWrite:
			if link.Link == none {
				link = Link{uncertain, fmt.Sprintf("Caused-by: #%d, but the author may not write to the repository", n), p.ID}
			}
			continue
		case link.Link != exact:
			link = Link{exact, fmt.Sprintf("Caused-by: #%d, from an author who may write to the repository", n), p.ID}
		}
		markEarliest(result.Blamed, p.ID, Mark{s.At, s.ID})
	}
	result.Signals[s.ID] = link
}

func markEarliest(marks map[uuid.UUID]Mark, promotion uuid.UUID, mark Mark) {
	if known, ok := marks[promotion]; !ok || mark.At.Before(known.At) {
		marks[promotion] = mark
	}
}

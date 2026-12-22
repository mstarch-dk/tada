package sidebyside

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
)

// way is how the pull requests are brought up to date.
type way string

const (
	all    way = "all after each merge"
	next   way = "only the next"
	row    way = "prepared row"
	ahead  way = "row with CI ahead"
	bundle way = "one bundle"
	free   way = "no rule" // merge without being up to date: the lower bound
)

var ways = []way{all, next, row, ahead, bundle, free}

// kase is what happens in the sitting.
type kase string

const (
	inOrder kase = "in order"
	closed  kase = "second one closed"
	between kase = "a person commits after the second"
	readAll kase = "everything read before"
)

var kases = []kase{inOrder, readAll, closed, between}

// durations are simulated. Those of gates, CI and reading belong to a project
// and a person, not to tada: TestFormula shows what holds for any of them.
type durations struct {
	gates, ci time.Duration
	read      time.Duration // a person reads one pull request
	look      time.Duration // until tada notices a change on the product
	sandboxes int           // gates that run at the same time
}

// example is a project with slow tests, for the cases that no formula covers.
var example = durations{gates: 20 * time.Minute, ci: 8 * time.Minute, read: 5 * time.Minute, look: time.Minute, sandboxes: 2}

// measure is what a sitting took.
type measure struct {
	Wait         time.Duration // the person has read a change and cannot merge it yet
	Night        int           // gates before the sitting, without those of each change alone
	Gates, CI    int           // begun in the sitting
	NightCI      int
	Updates      int // of a branch after the person could have approved it
	Unseen       int // states of main that no gate had tested
	push, answer time.Duration
}

type job struct {
	ci   bool
	what string // the tree of gates; the tree or commit of CI
	pass bool
	end  time.Duration
}

// sitting is a night and a morning, on a clock of its own. Everything in git
// and on the host is real; only gates, CI and reading take simulated time.
type sitting struct {
	t    *testing.T
	host host
	git  *gitclone.Clone
	way  way
	durations

	now       time.Duration
	notice    time.Duration // when tada looks at the product again; 0 if it is up to date
	morning   bool
	waiting   []Change
	first     map[string]string // the heads as tada opened them
	main      string            // as tada knows it
	left      []Left
	jobs      []job
	judged    map[string]bool
	ci        map[string]bool // passed, by commit, or by tree with CI ahead
	shown     map[string]bool // commits whose check is on the host
	opened    map[string]bool // bundles
	merged    []string
	byAPerson []string
	measure   measure
}

// night opens the pull requests, each made and judged on main alone, and
// prepares what the way allows.
func night(t *testing.T, h host, w way, d durations, names ...string) *sitting {
	t.Helper()
	git, err := gitclone.Open(t.Context(), filepath.Join(t.TempDir(), "clone"), h.remote("main"))
	require.NoError(t, err)
	s := &sitting{
		t: t, host: h, git: git, way: w, durations: d, first: map[string]string{},
		judged: map[string]bool{}, ci: map[string]bool{}, shown: map[string]bool{}, opened: map[string]bool{},
	}
	h.upToDate(t, w != free)
	s.main = s.fetch("main")
	for _, name := range names {
		s.propose(name, work[name]...)
	}
	s.act()
	for len(s.jobs) > 0 {
		s.step()
	}
	s.morning, s.now = true, 0
	return s
}

func (s *sitting) fetch(branch string) string {
	s.t.Helper()
	hash, err := s.git.Fetch(s.t.Context(), s.host.remote(branch), "refs/side/"+branch)
	require.NoError(s.t, err)
	return hash
}

func (s *sitting) tree(commit string) string {
	s.t.Helper()
	tree, err := s.git.Resolve(s.t.Context(), commit+"^{tree}")
	require.NoError(s.t, err)
	return tree
}

// propose is a run of tada: a change on main alone, its gates, its pull
// request, and CI on it.
func (s *sitting) propose(name string, edits ...edit) {
	s.t.Helper()
	dir := s.t.TempDir()
	run(s.t, dir, "git", "clone", "--quiet", "--branch", "main", login(s.host.remote("main")), ".")
	require.Equal(s.t, s.main, run(s.t, dir, "git", "rev-parse", "HEAD"))
	head := write(s.t, dir, "Change "+name, edits...)
	run(s.t, dir, "git", "push", "--quiet", "origin", "HEAD:refs/heads/tada/"+name)
	require.Equal(s.t, head, s.fetch("tada/"+name))
	require.True(s.t, judge(s.t, s.git, head, s.tree(head)), "%s passes alone", name)
	s.judged[s.tree(head)] = true
	s.host.open(s.t, name)
	s.host.pass(s.t, head)
	s.ci[head], s.ci[s.tree(head)], s.shown[head] = true, true, true
	s.first[name] = head
	s.waiting = append(s.waiting, Change{ID: name, Head: head})
}

func login(r gitclone.Remote) string {
	if r.User == "" {
		return r.URL
	}
	return strings.Replace(r.URL, "://", "://"+r.User+":"+r.Token+"@", 1)
}

// want is what should be tested, the most urgent first.
func (s *sitting) want() []Step {
	s.t.Helper()
	refused := func(tree string) bool { passed, known := s.judged[tree]; return known && !passed }
	make := func(changes []Change) []Step {
		steps, left, err := Row(s.t.Context(), s.git, s.main, changes, refused)
		require.NoError(s.t, err)
		s.left = append(s.left, left...)
		return steps
	}
	s.left = nil
	switch s.way {
	case all:
		var steps []Step
		for _, change := range s.waiting {
			steps = append(steps, make([]Change{change})...)
		}
		return steps
	case next:
		steps := make(s.waiting)
		return steps[:min(1, len(steps))]
	case row, ahead:
		return make(s.waiting)
	case bundle:
		steps := make(s.waiting)
		if len(steps) == 0 {
			return nil
		}
		last := steps[len(steps)-1]
		last.Change = Change{ID: "bundle-" + last.Tree[:8]}
		return []Step{last}
	}
	return nil
}

// act does everything that is possible now, and starts what takes time.
func (s *sitting) act() {
	s.t.Helper()
	if s.notice > 0 {
		return // tada has not seen yet what happened
	}
	steps := s.want()
	s.jobs = slices.DeleteFunc(s.jobs, func(j job) bool {
		return !j.ci && !slices.ContainsFunc(steps, func(p Step) bool { return p.Tree == j.what })
	})
	for i, p := range steps {
		if _, known := s.judged[p.Tree]; !known {
			s.start(job{what: p.Tree, pass: judge(s.t, s.git, p.Commit, p.Tree), end: s.now + s.gates})
			continue
		}
		result := p.Commit
		if s.way == ahead {
			result = p.Tree
			s.check(result)
		}
		if i > 0 && s.way != all {
			continue // its main is only foreseen
		}
		s.publish(p)
		s.check(result)
		if s.ci[result] && !s.shown[p.Commit] {
			s.host.pass(s.t, p.Commit)
			s.shown[p.Commit] = true
		}
	}
}

func (s *sitting) check(what string) {
	if !s.ci[what] {
		s.start(job{ci: true, what: what, pass: true, end: s.now + s.durations.ci})
	}
}

func (s *sitting) start(j job) {
	gates := 0
	for _, running := range s.jobs {
		if running.what == j.what {
			return
		}
		if !running.ci {
			gates++
		}
	}
	count := &s.measure.Night
	switch {
	case !j.ci && gates == s.sandboxes:
		return
	case j.ci && s.morning:
		count = &s.measure.CI
	case j.ci:
		count = &s.measure.NightCI
	case s.morning:
		count = &s.measure.Gates
	}
	*count++
	s.jobs = append(s.jobs, j)
}

// publish puts a step on the branch of its pull request.
func (s *sitting) publish(p Step) {
	s.t.Helper()
	if p.Commit == p.Head || s.opened[p.ID] {
		return
	}
	began := time.Now()
	require.NoError(s.t, Update(s.t.Context(), s.git, s.host.remote("tada/"+p.ID), p))
	s.measure.push += time.Since(began)
	if p.Head == "" {
		s.host.open(s.t, p.ID)
		s.opened[p.ID] = true
		return
	}
	s.measure.Updates++
	for i := range s.waiting {
		if s.waiting[i].ID == p.ID {
			s.waiting[i].Head = p.Commit
		}
	}
}

// step goes to the next moment at which something ends.
func (s *sitting) step() {
	s.t.Helper()
	at := s.notice
	for _, j := range s.jobs {
		if at == 0 || j.end < at {
			at = j.end
		}
	}
	require.NotZero(s.t, at, "nothing to wait for; left out: %v", s.left)
	s.now = at
	if s.notice > 0 && s.notice <= at {
		s.notice = 0
		s.main = s.fetch("main")
		for i, change := range s.waiting {
			s.waiting[i].Head = s.fetch("tada/" + change.ID)
		}
	}
	s.jobs = slices.DeleteFunc(s.jobs, func(j job) bool {
		if j.end > at {
			return false
		}
		if j.ci {
			s.ci[j.what] = true
		} else {
			s.judged[j.what] = j.pass
		}
		return true
	})
	s.act()
}

// reads lets the person read, while tada works.
func (s *sitting) reads(times int) {
	s.t.Helper()
	until := s.now + time.Duration(times)*s.read
	for {
		at := s.notice
		for _, j := range s.jobs {
			if at == 0 || j.end < at {
				at = j.end
			}
		}
		if at == 0 || at > until {
			s.now = until
			return
		}
		s.step()
	}
}

func (s *sitting) happened() {
	if s.notice == 0 {
		s.notice = s.now + s.look
	}
}

// ready is what the person sees on the pull request.
func (s *sitting) ready(id string) (string, bool) {
	s.t.Helper()
	if s.way == bundle {
		steps := s.want()
		return steps[0].Commit, s.notice == 0 && s.shown[steps[0].Commit]
	}
	at := slices.IndexFunc(s.waiting, func(c Change) bool { return c.ID == id })
	head := s.waiting[at].Head
	if s.way == free {
		return head, true
	}
	current, err := s.git.IsAncestor(s.t.Context(), s.fetch("main"), head)
	require.NoError(s.t, err)
	return head, current && s.shown[head]
}

// merges waits until the host allows the merge, and merges.
func (s *sitting) merges(id string) {
	s.t.Helper()
	began := s.now
	for {
		if head, ok := s.ready(id); ok {
			how := "squash"
			if s.way == bundle {
				id, how = s.want()[0].ID, "merge" // so that every head is in main
			}
			s.measure.Wait += s.now - began
			clock := time.Now()
			require.NoError(s.t, s.host.merge(s.t, id, head, how))
			s.measure.answer += time.Since(clock)
			break
		}
		s.step()
	}
	for _, change := range s.waiting {
		if s.way == bundle || change.ID == id {
			s.merged = append(s.merged, change.ID)
		}
	}
	s.waiting = slices.DeleteFunc(s.waiting, func(c Change) bool { return s.way == bundle || c.ID == id })
	main := s.fetch("main")
	if passed, known := s.judged[s.tree(main)]; !known {
		s.measure.Unseen++
	} else {
		require.True(s.t, passed)
	}
	s.happened()
}

func (s *sitting) closes(id string) {
	s.host.close(s.t, id)
	s.waiting = slices.DeleteFunc(s.waiting, func(c Change) bool { return c.ID == id })
	s.happened()
}

func (s *sitting) commits(edits ...edit) {
	s.byAPerson = append(s.byAPerson, s.host.commit(s.t, "main", edits...))
	s.happened()
}

// sit is a whole sitting with the five changes.
func sit(t *testing.T, h host, w way, k kase, d durations) measure {
	t.Helper()
	if k == readAll {
		d.read = 0
	}
	s := night(t, h, w, d, five...)
	require.Len(t, s.waiting, 5, "open at the same time")
	require.Empty(t, s.left)
	if w == bundle {
		s.reads(5)
		if k == closed {
			s.closes(five[1])
		}
		if k == between {
			s.commits(work["person"]...)
		}
		s.merges("")
	} else {
		for i, id := range five {
			s.reads(1)
			if i == 1 && k == closed {
				s.closes(id)
				continue
			}
			if i == 2 && k == between {
				s.commits(work["person"]...)
			}
			s.merges(id)
		}
	}
	s.nothingLost()
	return s.measure
}

// nothingLost: what was merged and what people wrote is in main, every other
// change is still on its branch, and so is every commit that tada opened.
func (s *sitting) nothingLost() {
	s.t.Helper()
	main := s.fetch("main")
	for id, first := range s.first {
		branch := s.fetch("tada/" + id)
		kept, err := s.git.IsAncestor(s.t.Context(), first, branch)
		require.NoError(s.t, err)
		require.True(s.t, kept, "the first commit of %s", id)
		if slices.Contains(s.merged, id) {
			s.contains(main, id)
		} else {
			s.contains(branch, id)
		}
	}
	for _, commit := range s.byAPerson {
		kept, err := s.git.IsAncestor(s.t.Context(), commit, main)
		require.NoError(s.t, err)
		require.True(s.t, kept, "the commit of a person")
	}
	require.True(s.t, judge(s.t, s.git, main, s.tree(main)), "main works at the end")
}

// contains checks that a commit has what a change wrote.
func (s *sitting) contains(commit, name string) {
	s.t.Helper()
	for _, e := range work[name] {
		content, err := s.git.Run(s.t.Context(), "cat-file", "blob", commit+":"+e.file)
		require.NoError(s.t, err)
		require.Contains(s.t, content, e.new, "%s in %s", name, e.file)
	}
}

// expected is the result that README.md and ADR-0010 name. It is the same on
// plain git and on Forgejo, because only gates, CI and reading take time here.
var expected = map[way]map[kase]string{
	all: {
		inOrder: "wait 1h36m0s, gates 0+10, CI 0+7, updates 7, untested 0",
		readAll: "wait 1h56m0s, gates 0+10, CI 0+7, updates 7, untested 0",
		closed:  "wait 1h7m0s, gates 0+7, CI 0+5, updates 5, untested 0",
		between: "wait 1h41m0s, gates 0+12, CI 0+7, updates 7, untested 0",
	},
	next: {
		inOrder: "wait 1h36m0s, gates 0+4, CI 0+4, updates 4, untested 0",
		readAll: "wait 1h56m0s, gates 0+4, CI 0+4, updates 4, untested 0",
		closed:  "wait 1h12m0s, gates 0+4, CI 0+3, updates 3, untested 0",
		between: "wait 1h41m0s, gates 0+5, CI 0+4, updates 4, untested 0",
	},
	row: {
		inOrder: "wait 16m0s, gates 4+0, CI 0+4, updates 4, untested 0",
		readAll: "wait 36m0s, gates 4+0, CI 0+4, updates 4, untested 0",
		closed:  "wait 34m0s, gates 4+3, CI 0+4, updates 4, untested 0",
		between: "wait 43m0s, gates 4+3, CI 0+5, updates 5, untested 0",
	},
	ahead: {
		inOrder: "wait 0s, gates 4+0, CI 4+0, updates 4, untested 0",
		readAll: "wait 4m0s, gates 4+0, CI 4+0, updates 4, untested 0",
		closed:  "wait 34m0s, gates 4+3, CI 4+3, updates 4, untested 0",
		between: "wait 39m0s, gates 4+3, CI 4+3, updates 5, untested 0",
	},
	bundle: {
		inOrder: "wait 0s, gates 1+0, CI 1+0, updates 0, untested 0",
		readAll: "wait 0s, gates 1+0, CI 1+0, updates 0, untested 0",
		closed:  "wait 29m0s, gates 1+1, CI 1+1, updates 0, untested 0",
		between: "wait 29m0s, gates 1+1, CI 1+1, updates 0, untested 0",
	},
	free: {
		inOrder: "wait 0s, gates 0+0, CI 0+0, updates 0, untested 4",
		readAll: "wait 0s, gates 0+0, CI 0+0, updates 0, untested 4",
		closed:  "wait 0s, gates 0+0, CI 0+0, updates 0, untested 3",
		between: "wait 0s, gates 0+0, CI 0+0, updates 0, untested 4",
	},
}

func (m measure) String() string {
	return fmt.Sprintf("wait %v, gates %d+%d, CI %d+%d, updates %d, untested %d",
		m.Wait, m.Night, m.Gates, m.NightCI, m.CI, m.Updates, m.Unseen)
}

func sittings(t *testing.T, newHost func(*testing.T) host) {
	t.Helper()
	for _, w := range ways {
		for _, k := range kases {
			t.Run(string(w)+", "+string(k), func(t *testing.T) {
				t.Parallel()
				got := sit(t, newHost(t), w, k, example)
				t.Logf("%s; real: updates %v, approvals and merges %v", got, got.push.Round(time.Millisecond), got.answer.Round(time.Millisecond))
				require.Equal(t, expected[w][k], got.String())
			})
		}
	}
}

// TestLocal runs on plain git. `make side-by-side-test` runs the same on Forgejo.
func TestLocal(t *testing.T) {
	sittings(t, newLocal)
	losses(t, newLocal)
}

// TestFormula shows the wait for five merges in order, for any project: from
// one whose tests take no time worth naming to one with hours of them.
func TestFormula(t *testing.T) {
	for gates, ci := range map[time.Duration]time.Duration{
		10 * time.Second: time.Second, 20 * time.Minute: 2 * time.Hour, 3 * time.Hour: 8 * time.Minute,
	} {
		t.Run(fmt.Sprintf("gates %v, CI %v", gates, ci), func(t *testing.T) {
			t.Parallel()
			d := durations{gates: gates, ci: ci, look: time.Minute, sandboxes: 2}
			for w, each := range map[way]time.Duration{
				all: d.look + gates + ci, next: d.look + gates + ci, row: d.look + ci, ahead: d.look, bundle: 0, free: 0,
			} {
				require.Equal(t, 4*each, sit(t, newLocal(t), w, inOrder, d).Wait, w)
			}
		})
	}
}

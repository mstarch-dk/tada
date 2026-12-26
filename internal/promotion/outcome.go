package promotion

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
)

// What becomes of a merged change (ADR-0018). integrations asks GitHub, and
// GitHub never calls tada, so the platform needs no public address. Only fixed
// patterns are read; no text of a signal is kept, and nothing here can start a
// run or reach an agent.

// Window is the time after a merge in which a revert counts in the revert rate.
const Window = 30 * 24 * time.Hour

var (
	// Git writes this for git revert, and GitHub for its revert button.
	revertsCommit = regexp.MustCompile(`(?m)^This reverts commit ([0-9a-f]{40}|[0-9a-f]{64})\b`)
	// GitHub's revert button writes "Reverts <owner>/<repository>#<n>".
	revertsPull = regexp.MustCompile(`(?m)^Reverts ([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#([0-9]{1,9})[ \t]*$`)
	causedBy    = regexp.MustCompile(`(?m)^Caused-by: #([0-9]{1,9})[ \t]*$`)
	validLogin  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}(\[bot\])?$`)
	validHash   = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	// commitMessage, which only tada writes on the branch of a promotion.
	// The older ones do not name the item.
	tadaCommit = regexp.MustCompile(`^Change of tada run ([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})( for [A-Z0-9.-]{1,60})?$`)
)

const (
	maxText    = 64 << 10 // of a message or a pull request that is read
	maxTargets = 20       // of one signal
	maxCommits = 250      // that one merge put on main; GitHub lists no more
	maxPages   = 20       // of pull requests in one look
)

// normal makes the line ends of a web form those of git, and cuts long texts.
func normal(text string) string {
	if len(text) > maxText {
		text = text[:maxText]
	}
	return strings.ReplaceAll(text, "\r\n", "\n")
}

// revertedCommits are the commits that a commit message says it reverts.
func revertedCommits(message string) []string {
	var found []string
	for _, match := range revertsCommit.FindAllStringSubmatch(normal(message), -1) {
		if !slices.Contains(found, match[1]) && len(found) < maxTargets {
			found = append(found, match[1])
		}
	}
	return found
}

// revertedPulls are the pull requests of product that a pull request says it
// reverts.
func revertedPulls(body, product string) []int32 {
	var found []int32
	for _, match := range revertsPull.FindAllStringSubmatch(normal(body), -1) {
		if match[1] != "" && !strings.EqualFold(match[1], product) {
			continue // another repository
		}
		found = addNumber(found, match[2])
	}
	return found
}

// blamedPulls are the pull requests that a pull request names with Caused-by.
func blamedPulls(body string) []int32 {
	var found []int32
	for _, match := range causedBy.FindAllStringSubmatch(normal(body), -1) {
		found = addNumber(found, match[1])
	}
	return found
}

func addNumber(found []int32, text string) []int32 {
	n, err := strconv.ParseInt(text, 10, 32)
	if err != nil || n <= 0 || slices.Contains(found, int32(n)) || len(found) >= maxTargets {
		return found
	}
	return append(found, int32(n))
}

// has says whether the clone has a commit.
func has(ctx context.Context, clone *gitclone.Clone, hash string) bool {
	_, err := clone.Run(ctx, "cat-file", "-e", hash+"^{commit}")
	return err == nil
}

// mergeCommits returns what the merge of a pull request put on main, the merge
// commit of GitHub last: for a merge commit, it and the commits below it that
// main did not have; for a squash, the one commit; for a rebase, each new
// commit. A rebase is told from a squash by the commits of the pull request:
// GitHub keeps their messages and the dates of their authors.
func (k *Keeper) mergeCommits(ctx context.Context, clone *gitclone.Clone, product string, pull Pull) ([]string, error) {
	if !validHash.MatchString(pull.MergeCommit) {
		return nil, fmt.Errorf("pull request %d has the merge commit %q", pull.Number, pull.MergeCommit)
	}
	if !has(ctx, clone, pull.MergeCommit) {
		remote, err := k.GitHub.Remote(ctx, product, "main")
		if err != nil {
			return nil, err
		}
		if _, err := clone.Fetch(ctx, remote, "refs/sync/outcome"); err != nil {
			return nil, err
		}
	}
	last, err := clone.Read(ctx, pull.MergeCommit)
	if err != nil {
		return nil, err
	}
	if len(last.Parents) > 1 {
		out, err := clone.Run(ctx, "rev-list", "--reverse", fmt.Sprintf("--max-count=%d", maxCommits), last.Hash, "^"+last.Parents[0])
		if err != nil {
			return nil, err
		}
		return strings.Fields(out), nil
	}
	commits, err := k.GitHub.PullCommits(ctx, product, pull.Number)
	if err != nil {
		return nil, err
	}
	// A rebase leaves out the merges of main into the branch.
	commits = slices.DeleteFunc(commits, func(c PullCommit) bool { return len(c.Parents) > 1 })
	return rebased(ctx, clone, last, commits), nil
}

// rebased finds the commits of a pull request on main, below last. If they are
// not there, the merge was a squash, and only last is the merge. GitHub lists
// the commits oldest first, and the stand-in newest first, so both are tried;
// each commit must match in its place.
func rebased(ctx context.Context, clone *gitclone.Clone, last gitclone.Commit, commits []PullCommit) []string {
	if len(commits) < 2 || len(commits) > maxCommits {
		return []string{last.Hash}
	}
	if found := chain(ctx, clone, last, commits); found != nil {
		return found
	}
	reversed := slices.Clone(commits)
	slices.Reverse(reversed)
	if found := chain(ctx, clone, last, reversed); found != nil {
		return found
	}
	return []string{last.Hash}
}

// chain returns the commits below last, the oldest first, if they have the
// messages and the dates of the authors of commits, in this order. Otherwise nil.
func chain(ctx context.Context, clone *gitclone.Clone, last gitclone.Commit, commits []PullCommit) []string {
	found := make([]string, len(commits))
	at := last
	for i := len(commits) - 1; i >= 0; i-- {
		author, err := time.Parse(time.RFC3339, at.Author)
		if err != nil || len(at.Parents) != 1 || at.Message != strings.TrimSpace(normal(commits[i].Commit.Message)) ||
			!author.Equal(commits[i].Commit.Author.Date) {
			return nil
		}
		found[i] = at.Hash
		if i > 0 {
			if at, err = clone.Read(ctx, at.Parents[0]); err != nil {
				return nil
			}
		}
	}
	return found
}

// watch reads what happened on the product since the last look, at most once an
// interval, and works out again what is linked to which promotion. It runs in
// the round of the keeper, under the lock of the repository.
func (k *Keeper) watch(ctx context.Context, repository db.ListRepositoriesRow, clone *gitclone.Clone) error {
	q := db.New(k.Pool)
	state, err := q.GetOutcomeWatch(ctx, repository.ID)
	seen := err == nil
	if err != nil && !isNoRows(err) {
		return err
	}
	if seen && time.Since(state.WatchedAt.Time) < cmp.Or(k.Watch, time.Hour) {
		return nil
	}
	first, err := q.FirstPromotion(ctx, repository.ID)
	if err != nil || !first.Valid {
		return err // before the first promotion, nothing can be about tada
	}
	started := time.Now()
	remote, err := k.GitHub.Remote(ctx, repository.ProductName, "main")
	if err != nil {
		return err
	}
	main, err := clone.Fetch(ctx, remote, "refs/sync/outcome")
	if err != nil {
		return err
	}

	since := first.Time.Add(-time.Hour)
	list := []string{"rev-list", "--reverse", "--max-count=10000", main}
	if seen {
		since = state.PullsUntil.Time.Add(-10 * time.Minute) // a signal is kept only once
		if kept, err := clone.IsAncestor(ctx, state.MainCommit, main); err == nil && kept {
			list = append(list, "^"+state.MainCommit)
		} else {
			log.Printf("outcome: the main branch of %s was rewritten; it is read again from the first promotion", repository.ProductName)
			list = append(list, "--since="+first.Time.Add(-time.Hour).Format(time.RFC3339))
		}
	} else {
		list = append(list, "--since="+since.Format(time.RFC3339))
	}
	out, err := clone.Run(ctx, list...)
	if err != nil {
		return err
	}
	for _, hash := range strings.Fields(out) {
		commit, err := clone.Read(ctx, hash)
		if err != nil {
			return err
		}
		targets := revertedCommits(commit.Message)
		if len(targets) == 0 {
			continue
		}
		at, err := time.Parse(time.RFC3339, commit.Date)
		if err != nil {
			return err
		}
		if err := k.signal(ctx, repository, db.AddOutcomeSignalParams{
			Kind: "revert", CommitSha: pgtype.Text{String: hash, Valid: true}, Commits: []string{hash}, TargetCommits: targets,
			OccurredAt: pgtype.Timestamptz{Time: at, Valid: true},
		}); err != nil {
			return err
		}
	}

	pulls, err := k.GitHub.MergedPulls(ctx, repository.ProductName, since, maxPages)
	if err != nil {
		return err
	}
	for _, pull := range pulls {
		if err := k.pullSignals(ctx, repository, clone, pull); err != nil {
			return err
		}
	}
	if err := k.link(ctx, repository, clone); err != nil {
		return err
	}
	if err := k.edits(ctx, repository, clone); err != nil {
		return err
	}
	return q.SetOutcomeWatch(ctx, db.SetOutcomeWatchParams{
		RepositoryID: repository.ID, MainCommit: main, PullsUntil: pgtype.Timestamptz{Time: started, Valid: true},
	})
}

// pullSignals keeps what a merged pull request says, and who wrote it.
func (k *Keeper) pullSignals(ctx context.Context, repository db.ListRepositoriesRow, clone *gitclone.Clone, pull Pull) error {
	q := db.New(k.Pool)
	reverts, blames := revertedPulls(pull.Body, repository.ProductName), blamedPulls(pull.Body)
	if len(reverts) == 0 && len(blames) == 0 {
		return nil
	}
	known := func(kind string) (bool, error) {
		return q.HasOutcomeSignal(ctx, db.HasOutcomeSignalParams{RepositoryID: repository.ID, Kind: kind, PullRequestNumber: pull.Number})
	}
	var author pgtype.Text
	var canWrite pgtype.Bool
	if login := pull.User.Login; validLogin.MatchString(login) {
		author = pgtype.Text{String: login, Valid: true}
	}
	ask := func() error {
		if canWrite.Valid || !author.Valid {
			return nil
		}
		can, err := k.GitHub.CanWrite(ctx, repository.ProductName, author.String)
		canWrite = pgtype.Bool{Bool: can, Valid: err == nil}
		return err
	}
	signal := db.AddOutcomeSignalParams{
		PullRequestNumber: pgtype.Int4{Int32: pull.Number, Valid: true}, OccurredAt: pgtype.Timestamptz{Time: *pull.MergedAt, Valid: true},
	}
	if len(reverts) > 0 {
		if done, err := known("revert"); err != nil || done {
			return err
		}
		commits, err := k.mergeCommits(ctx, clone, repository.ProductName, pull)
		if err != nil {
			return err
		}
		if err := ask(); err != nil {
			return err
		}
		revert := signal
		revert.Kind, revert.Commits, revert.TargetPulls, revert.Author, revert.AuthorCanWrite = "revert", commits, reverts, author, canWrite
		if err := k.signal(ctx, repository, revert); err != nil {
			return err
		}
	}
	if len(blames) > 0 {
		if done, err := known("blame"); err != nil || done {
			return err
		}
		if err := ask(); err != nil {
			return err
		}
		blame := signal
		blame.Kind, blame.TargetPulls, blame.Author, blame.AuthorCanWrite = "blame", blames, author, canWrite
		return k.signal(ctx, repository, blame)
	}
	return nil
}

var errKnown = errors.New("the signal is known")

// signal keeps a signal once, with its event in the audit log.
func (k *Keeper) signal(ctx context.Context, repository db.ListRepositoriesRow, s db.AddOutcomeSignalParams) error {
	s.RepositoryID = repository.ID
	// The columns are NOT NULL.
	s.Commits, s.TargetCommits, s.TargetPulls = append([]string{}, s.Commits...), append([]string{}, s.TargetCommits...), append([]int32{}, s.TargetPulls...)
	about := map[string]any{"kind": s.Kind, "commits": s.Commits, "target_commits": s.TargetCommits, "target_pulls": s.TargetPulls}
	if s.CommitSha.Valid {
		about["commit"] = s.CommitSha.String
	} else {
		about["pull_request"] = s.PullRequestNumber.Int32
	}
	if s.Author.Valid {
		about["author"], about["author_can_write"] = s.Author.String, s.AuthorCanWrite.Bool
	}
	data, err := json.Marshal(about)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		event, err := q.WriteEventID(ctx, db.WriteEventIDParams{Type: "outcome.signal", Service: "integrations", RepositoryID: repository.ID, Data: data})
		if err != nil {
			return err
		}
		s.EventID = event
		if _, err := q.AddOutcomeSignal(ctx, s); isNoRows(err) {
			return errKnown // and the event goes too
		} else {
			return err
		}
	})
	if errors.Is(err, errKnown) {
		return nil
	}
	return err
}

// revertsMerged is the reason of a revert that counts.
const revertsMerged = "reverts the merged change"

// Links of a signal.
const (
	exact     = "exact"
	uncertain = "uncertain"
	cancelled = "cancelled"
	none      = "none"
)

type promoted struct {
	ID      uuid.UUID
	Number  int32
	Commits []string
	Merged  time.Time
}

type signal struct {
	ID            int64
	Kind          string
	Commit        string // or
	Pull          int32
	Commits       []string
	TargetCommits []string
	TargetPulls   []int32
	CanWrite      bool
	At            time.Time
}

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

func short(hash string) string { return hash[:min(len(hash), 12)] }

// group is one revert: the signals that share commits, such as a commit on main
// and the pull request that brought it.
type group struct {
	members    []*signal
	at         time.Time
	promotions []uuid.UUID // reverted exactly
	groups     []int       // reverts of these reverts
	unsure     string      // why a link is not certain
}

// links works out the links of all signals of a repository. tadaRuns are the
// reverted commits that tada did not record, but that say they are a change of
// tada. Only a certain link counts (ADR-0018, rule 1).
func links(promotions []promoted, signals []signal, tadaRuns map[string]string) Links {
	result := Links{Signals: map[int64]Link{}, Reverted: map[uuid.UUID]Mark{}, Blamed: map[uuid.UUID]Mark{}}
	byCommit, byPull := map[string]*promoted{}, map[int32]*promoted{}
	for i := range promotions {
		p := &promotions[i]
		byPull[p.Number] = p
		for _, c := range p.Commits {
			byCommit[c] = p
		}
	}

	// One group for the signals that share a commit.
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
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	owner := map[string]int{}
	for i, s := range reverts {
		for _, c := range s.Commits {
			if j, ok := owner[c]; ok {
				parent[find(i)] = find(j)
			} else {
				owner[c] = i
			}
		}
	}
	index := map[int]int{}
	var groups []*group
	for i, s := range reverts {
		root := find(i)
		g, ok := index[root]
		if !ok {
			g = len(groups)
			index[root] = g
			groups = append(groups, &group{at: s.At})
		}
		groups[g].members = append(groups[g].members, s)
		if s.At.Before(groups[g].at) {
			groups[g].at = s.At
		}
	}
	commitGroup, pullGroup := map[string]int{}, map[int32]int{}
	for g, gr := range groups {
		for _, s := range gr.members {
			for _, c := range s.Commits {
				commitGroup[c] = g
			}
			if s.Pull != 0 {
				pullGroup[s.Pull] = g
			}
		}
	}

	// What each revert names.
	for g, gr := range groups {
		for _, s := range gr.members {
			for _, c := range s.TargetCommits {
				if p := byCommit[c]; p != nil {
					gr.promotions = append(gr.promotions, p.ID)
				} else if other, ok := commitGroup[c]; ok && other != g {
					gr.groups = append(gr.groups, other)
				} else if run := tadaRuns[c]; run != "" && gr.unsure == "" {
					gr.unsure = fmt.Sprintf("reverts the commit %s, which says that it is the change of tada run %s, but tada did not record its merge", short(c), run)
				}
			}
			for _, n := range s.TargetPulls {
				p, other := byPull[n], -1
				if o, ok := pullGroup[n]; ok && o != g && groups[o].at.Before(s.At) {
					other = o
				}
				if p != nil && !p.Merged.Before(s.At) {
					p = nil // a text can name a later pull request
				}
				switch {
				case p == nil && other < 0:
				case !s.CanWrite:
					if gr.unsure == "" {
						gr.unsure = fmt.Sprintf("pull request #%d says Reverts #%d, but its author may not write to the repository", s.Pull, n)
					}
				case p != nil:
					gr.promotions = append(gr.promotions, p.ID)
				default:
					gr.groups = append(gr.groups, other)
				}
			}
		}
	}

	// A revert counts unless a revert of it counts.
	targeters := make([][]int, len(groups))
	for g, gr := range groups {
		for _, t := range gr.groups {
			targeters[t] = append(targeters[t], g)
		}
	}
	const (
		unknown = iota
		working
		counts
		undone
	)
	state := make([]int, len(groups))
	var active func(int) bool
	active = func(g int) bool {
		switch state[g] {
		case working:
			return false // a loop of texts; it cancels nothing
		case counts, undone:
			return state[g] == counts
		}
		state[g] = working
		is := true
		for _, t := range targeters[g] {
			if active(t) {
				is = false
			}
		}
		state[g] = undone
		if is {
			state[g] = counts
		}
		return is
	}
	// The promotion that a revert is about, also through reverts of reverts.
	var about func(g int, seen map[int]bool) uuid.UUID
	about = func(g int, seen map[int]bool) uuid.UUID {
		if len(groups[g].promotions) > 0 {
			return groups[g].promotions[0]
		}
		seen[g] = true
		for _, t := range groups[g].groups {
			if !seen[t] {
				if p := about(t, seen); p != uuid.Nil {
					return p
				}
			}
		}
		return uuid.Nil
	}

	for g, gr := range groups {
		promotion := about(g, map[int]bool{})
		first := gr.members[0]
		for _, s := range gr.members {
			if s.At.Before(first.At) || s.At.Equal(first.At) && s.ID < first.ID {
				first = s
			}
		}
		var link Link
		switch {
		case promotion != uuid.Nil && !active(g):
			link = Link{cancelled, "a later revert undid this revert", promotion}
		case len(gr.promotions) > 0:
			link = Link{exact, revertsMerged, promotion}
			for _, p := range gr.promotions {
				if mark, ok := result.Reverted[p]; !ok || gr.at.Before(mark.At) {
					result.Reverted[p] = Mark{gr.at, first.ID}
				}
			}
		case promotion != uuid.Nil:
			link = Link{exact, "reverts a revert of the merged change", promotion}
		case gr.unsure != "":
			link = Link{uncertain, gr.unsure, uuid.Nil}
		default:
			link = Link{none, "", uuid.Nil}
		}
		for _, s := range gr.members {
			result.Signals[s.ID] = link
		}
	}

	for i := range signals {
		s := &signals[i]
		if s.Kind != "blame" {
			continue
		}
		link := Link{none, "", uuid.Nil}
		for _, n := range s.TargetPulls {
			p := byPull[n]
			if p == nil || !p.Merged.Before(s.At) {
				continue
			}
			if !s.CanWrite {
				if link.Link == none {
					link = Link{uncertain, fmt.Sprintf("Caused-by: #%d, but the author may not write to the repository", n), p.ID}
				}
				continue
			}
			if link.Link != exact {
				link = Link{exact, fmt.Sprintf("Caused-by: #%d, from an author who may write to the repository", n), p.ID}
			}
			if mark, ok := result.Blamed[p.ID]; !ok || s.At.Before(mark.At) {
				result.Blamed[p.ID] = Mark{s.At, s.ID}
			}
		}
		result.Signals[s.ID] = link
	}
	return result
}

// link works out the links again from all signals, and keeps what changed.
func (k *Keeper) link(ctx context.Context, repository db.ListRepositoriesRow, clone *gitclone.Clone) error {
	q := db.New(k.Pool)
	rows, err := q.ListMergedPromotions(ctx, repository.ID)
	if err != nil {
		return err
	}
	stored, err := q.ListOutcomeSignals(ctx, repository.ID)
	if err != nil {
		return err
	}
	var promotions []promoted
	known := map[string]bool{}
	for _, row := range rows {
		promotions = append(promotions, promoted{ID: row.ID.Bytes, Number: row.PullRequestNumber.Int32, Commits: row.MergeCommits, Merged: row.MergedAt.Time})
		for _, c := range row.MergeCommits {
			known[c] = true
		}
	}
	var signals []signal
	tadaRuns := map[string]string{}
	for _, row := range stored {
		signals = append(signals, signal{
			ID: row.ID, Kind: row.Kind, Commit: row.CommitSha, Pull: row.PullRequestNumber, Commits: row.Commits,
			TargetCommits: row.TargetCommits, TargetPulls: row.TargetPulls, CanWrite: row.AuthorCanWrite, At: row.OccurredAt.Time,
		})
		for _, c := range row.Commits {
			known[c] = true
		}
	}
	for _, s := range signals {
		for _, c := range s.TargetCommits {
			if known[c] || tadaRuns[c] != "" || !has(ctx, clone, c) {
				continue
			}
			if commit, err := clone.Read(ctx, c); err == nil {
				if match := tadaCommit.FindStringSubmatch(commit.Message); match != nil {
					tadaRuns[c] = match[1]
				}
			}
		}
	}
	result := links(promotions, signals, tadaRuns)

	return pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		for _, row := range stored {
			link := result.Signals[row.ID]
			promotion := pgtype.UUID{Bytes: link.Promotion, Valid: link.Promotion != uuid.Nil}
			if link.Link == row.Link && link.Reason == row.LinkReason && promotion == row.PromotionID {
				continue
			}
			if err := q.SetOutcomeLink(ctx, db.SetOutcomeLinkParams{ID: row.ID, Link: link.Link, LinkReason: link.Reason, PromotionID: promotion}); err != nil {
				return err
			}
		}
		for _, row := range rows {
			if err := setOutcome(ctx, q, repository, row, result); err != nil {
				return err
			}
		}
		return nil
	})
}

// setOutcome keeps what changed for one promotion, with an event about its run.
func setOutcome(ctx context.Context, q *db.Queries, repository db.ListRepositoriesRow, row db.ListMergedPromotionsRow, result Links) error {
	id := uuid.UUID(row.ID.Bytes)
	number := row.PullRequestNumber.Int32
	mark, reverted := result.Reverted[id]
	switch {
	case reverted && (!row.RevertedAt.Valid || !row.RevertedAt.Time.Equal(mark.At)):
		event, err := outcomeEvent(ctx, q, row.RunID, repository.ID, "promotion.reverted", map[string]any{
			"pull_request": number, "signal": mark.Signal, "reverted_at": mark.At})
		if err != nil {
			return err
		}
		if err := q.SetReverted(ctx, db.SetRevertedParams{PromotionID: row.ID,
			RevertedAt: pgtype.Timestamptz{Time: mark.At, Valid: true}, RevertEventID: pgtype.Int8{Int64: event, Valid: true}}); err != nil {
			return err
		}
	case !reverted && row.RevertedAt.Valid:
		event, err := outcomeEvent(ctx, q, row.RunID, repository.ID, "promotion.revert_cancelled", map[string]any{"pull_request": number})
		if err != nil {
			return err
		}
		if err := q.SetReverted(ctx, db.SetRevertedParams{PromotionID: row.ID, RevertEventID: pgtype.Int8{Int64: event, Valid: true}}); err != nil {
			return err
		}
	}
	if mark, blamed := result.Blamed[id]; blamed && (!row.BlamedAt.Valid || !row.BlamedAt.Time.Equal(mark.At)) {
		event, err := outcomeEvent(ctx, q, row.RunID, repository.ID, "promotion.blamed", map[string]any{
			"pull_request": number, "signal": mark.Signal, "blamed_at": mark.At})
		if err != nil {
			return err
		}
		return q.SetBlamed(ctx, db.SetBlamedParams{PromotionID: row.ID,
			BlamedAt: pgtype.Timestamptz{Time: mark.At, Valid: true}, BlameEventID: pgtype.Int8{Int64: event, Valid: true}})
	}
	return nil
}

// outcomeEvent is about the run of a promotion, so that its manifest can be found.
func outcomeEvent(ctx context.Context, q *db.Queries, run, repository pgtype.UUID, kind string, data map[string]any) (int64, error) {
	about, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	event := db.WriteEventIDParams{Type: kind, Service: "integrations", RepositoryID: repository, RunID: run, Data: about}
	// A run that was deleted after its time keeps its id in the log.
	if change, err := q.GetChange(ctx, run); err == nil {
		event.WorkItemID = change.WorkItemID
	} else if !isNoRows(err) {
		return 0, err
	}
	return q.WriteEventID(ctx, event)
}

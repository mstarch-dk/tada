// Package scoreboard says which models did which work, how much of it was
// accepted, and what that cost (TASK-21.25). It only reads, and never changes a
// model. See README.md for what each word means.
package scoreboard

import (
	"cmp"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/modelgateway"
	"tada/internal/promotion"
)

const (
	implementer = "implementer"
	reviewer    = "reviewer"
	planner     = "planner"

	// leastItems with a result, for an interval of the cost and for a ranking.
	// Below it, the interval of a share is wider than 50 points.
	leastItems = 10
	z          = 1.96 // of a 95 % interval
	resamples  = 2000
)

// end is what became of an item for one model, or what a run says about it.
type end int

const (
	apart end = iota // not because of the model, so an older run can say more
	unchanged
	edited
	editUnknown
	reverted
	closed
	notFinished
	open
	other
	unclear
)

func (e end) accepted() bool { return e == unchanged || e == edited || e == editUnknown }

// endOf says what one run means for the model of its row.
func endOf(r db.ListWorkOfModelsRow) end {
	free := r.Settled && r.Cause != "model" // somebody or a rule has said that it was not the model
	switch {
	case r.Promotion == "replaced": // the run that has its pull request now says more
		return open
	case r.FollowsUp && r.Promotion == "": // the pull request stayed as it was
		return apart
	case r.Promotion == "merged" && r.Reverted:
		return reverted
	case r.Promotion == "merged" && !r.EditKnown, r.PlanApproved && r.Result == "plan":
		return editUnknown
	case r.Promotion == "merged" && r.CodeEdited:
		return edited
	case r.Promotion == "merged":
		return unchanged
	case r.Result == "":
		return open
	case r.Result == "stopped":
		return apart // by a person, which says nothing about anybody
	case r.Result == "plan" && r.PlanDeclined:
		if free {
			return apart
		}
		return closed
	case r.Result == "question", r.Result == "split", r.Result == "not_needed":
		return other
	case r.Result != "failed": // a change, a plan or a draft
		switch byPerson := r.WithdrawnReason == promotion.ClosedOnGitHub || strings.HasPrefix(r.WithdrawnReason, promotion.Rejected); {
		case r.WithdrawnReason == "":
			return open
		case byPerson && !free:
			return closed
		}
		return apart // tada took it back, such as when it no longer fits on main
	case r.Cause == "" || !r.Settled:
		return unclear
	case free:
		return apart
	case (r.BlamedRole == reviewer) != (r.Role == reviewer):
		return apart // it was the model of the other role
	}
	return notFinished
}

// item is the work of one version of a model in one role on one item.
type item struct {
	end                  end
	kind                 string // the type of work
	cost, seconds, freed int64  // freed is the cost of runs that stand apart
}

// itemOf judges an item by the runs of one model, the newest first. The last run
// that says something about the model counts, but a merge always does.
func itemOf(runs []db.ListWorkOfModelsRow) item {
	i := item{end: apart, kind: runs[0].WorkType}
	for _, r := range runs {
		e := endOf(r)
		if e == apart {
			i.freed += r.CostMicroeuro
			continue
		}
		i.cost += r.CostMicroeuro
		i.seconds += r.Seconds
		if merged := e.accepted() || e == reverted; i.end == apart || merged && !i.end.accepted() && i.end != reverted {
			i.end, i.kind = e, r.WorkType
		}
	}
	return i
}

// served is one version of a model at its provider. Another version is another
// model for whoever chooses, also under the same name.
type served struct{ provider, model, version string }

func servedBy(r db.ListWorkOfModelsRow) served {
	provider := r.Provider
	if provider == "" { // the run ended before the first call
		provider, _ = modelgateway.About(r.Model)
	}
	return served{provider, r.Model, r.Version}
}

// label names it in a ranking.
func label(s *tadav1.ModelScore) string {
	switch {
	case s.Version != "":
		return s.Model + " (" + s.Version + ")"
	case s.VersionUnknown:
		return s.Model + " (version not known)"
	}
	return s.Model
}

type key struct {
	role, kind string
	served
}

// score counts the rows of ListWorkOfModels.
func score(rows []db.ListWorkOfModelsRow) (scores []*tadav1.ModelScore, rankings []*tadav1.Ranking) {
	type who struct {
		item [16]byte
		role string
		served
	}
	works := map[who][]db.ListWorkOfModelsRow{}
	planned := map[[16]byte]bool{}
	for _, r := range rows {
		if r.Role == planner && r.Result == "plan" {
			// Only the last model that changed a plan has its approval. The rows
			// of an item are the newest first.
			if planned[r.WorkItemID.Bytes] {
				r.Result, r.PlanApproved = "split", false // it left its work to a later run
			}
			planned[r.WorkItemID.Bytes] = true
		}
		w := who{r.WorkItemID.Bytes, r.Role, servedBy(r)}
		works[w] = append(works[w], r)
	}
	groups := map[key][]item{}
	for w, runs := range works {
		i := itemOf(runs)
		k := key{w.role, i.kind, w.served}
		groups[k] = append(groups[k], i)
	}
	order := func(a, b key) int {
		return cmp.Or(cmp.Compare(a.role, b.role), cmp.Compare(a.kind, b.kind), cmp.Compare(a.model, b.model), cmp.Compare(a.provider, b.provider), cmp.Compare(a.version, b.version))
	}
	ranked := map[string][]*tadav1.ModelScore{}
	for _, k := range slices.SortedFunc(maps.Keys(groups), order) {
		s := scoreOf(k, groups[k])
		scores = append(scores, s)
		if k.role == implementer {
			ranked[k.kind] = append(ranked[k.kind], s)
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(ranked)) {
		rankings = append(rankings, rank(kind, ranked[kind]))
	}
	return scores, rankings
}

func results(s *tadav1.ModelScore) (accepted, all int32) {
	accepted = s.Unchanged + s.Edited + s.EditUnknown
	return accepted, accepted + s.Reverted + s.Closed + s.NotFinished
}

func scoreOf(k key, items []item) *tadav1.ModelScore {
	s := &tadav1.ModelScore{
		Role: k.role, Provider: k.provider, Model: k.model, Version: k.version, Type: k.kind,
		VersionUnknown: k.version == "" && modelgateway.NamesVersions(k.provider),
	}
	places := map[end]*int32{
		apart: &s.Apart, unchanged: &s.Unchanged, edited: &s.Edited, editUnknown: &s.EditUnknown, reverted: &s.Reverted,
		closed: &s.Closed, notFinished: &s.NotFinished, open: &s.Open, other: &s.OtherEnd, unclear: &s.Unclear,
	}
	var costs, seconds []sample
	for _, i := range items {
		*places[i.end]++
		s.CostApartMicroeuro += i.freed
		if i.end == open || i.end == apart {
			continue
		}
		s.CostMicroeuro += i.cost
		costs = append(costs, sample{float64(i.cost), i.end.accepted()})
		seconds = append(seconds, sample{float64(i.seconds), i.end.accepted()})
	}
	accepted, all := results(s)
	s.Accepted = share(accepted, all, s.Unclear)
	s.CostPerAccepted, s.SecondsPerAccepted = perAccepted(costs, all), perAccepted(seconds, all)
	return s
}

// share is accepted of all, with the interval of Wilson, which also holds for few
// items and for 0 and 100 %. It reaches from the case that none of the unclear
// items counts as accepted to the case that each does.
func share(accepted, all, unclear int32) *tadav1.Figure {
	if all == 0 {
		return nil
	}
	low, _ := wilson(float64(accepted), float64(all+unclear))
	_, high := wilson(float64(accepted+unclear), float64(all+unclear))
	return &tadav1.Figure{Value: float64(accepted) / float64(all), HasInterval: true, Low: low, High: high}
}

func wilson(hits, n float64) (low, high float64) {
	p, z2 := hits/n, z*z
	middle, half := (p+z2/(2*n))/(1+z2/n), z/(1+z2/n)*math.Sqrt(p*(1-p)/n+z2/(4*n*n))
	return max(0, middle-half), min(1, middle+half)
}

// sample is what one item took, and whether it was accepted.
type sample struct {
	took     float64
	accepted bool
}

func ratio(samples []sample, pick func(int) int) float64 {
	sum, accepted := 0.0, 0.0
	for i := range samples {
		s := samples[pick(i)]
		sum += s.took
		if s.accepted {
			accepted++
		}
	}
	if accepted == 0 {
		return math.Inf(1)
	}
	return sum / accepted
}

// perAccepted is what all items took, for each accepted one. Its interval comes
// from drawing the items again and again (bootstrap), because the costs of items
// have no known distribution. With few items that would look too certain, so
// there is none.
func perAccepted(samples []sample, all int32) *tadav1.Figure {
	value := ratio(samples, func(i int) int { return i })
	if math.IsInf(value, 1) {
		return nil
	}
	f := &tadav1.Figure{Value: value}
	if all < leastItems {
		return f
	}
	// Always the same draws, in a fixed order, so that the same data gives the same figures.
	slices.SortFunc(samples, func(a, b sample) int {
		return cmp.Or(cmp.Compare(a.took, b.took), cmp.Compare(btoi(a.accepted), btoi(b.accepted)))
	})
	draw := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // statistics, no secret
	drawn := make([]float64, resamples)
	for i := range drawn {
		drawn[i] = ratio(samples, func(int) int { return draw.IntN(len(samples)) })
	}
	slices.Sort(drawn)
	f.HasInterval, f.Low, f.High = true, drawn[resamples/40], drawn[resamples-1-resamples/40]
	if math.IsInf(f.High, 1) {
		f.High, f.NoHigh = 0, true
	}
	return f
}

// rank orders the implementers of one type of work that have enough items, by the
// worse end of their interval, so that luck with few items does not win.
func rank(kind string, scores []*tadav1.ModelScore) *tadav1.Ranking {
	r := &tadav1.Ranking{Type: kind}
	enough := slices.DeleteFunc(slices.Clone(scores), func(s *tadav1.ModelScore) bool {
		_, all := results(s)
		return all < leastItems
	})
	if len(enough) < 2 {
		return r
	}
	slices.SortStableFunc(enough, func(a, b *tadav1.ModelScore) int { return cmp.Compare(b.Accepted.Low, a.Accepted.Low) })
	r.ByAccepted = models(enough)
	r.AcceptedClose = enough[1].Accepted.High > enough[0].Accepted.Low

	paid := slices.DeleteFunc(slices.Clone(enough), func(s *tadav1.ModelScore) bool { return s.CostPerAccepted == nil })
	if len(paid) < 2 {
		return r
	}
	high := func(s *tadav1.ModelScore) float64 {
		if s.CostPerAccepted.NoHigh {
			return math.Inf(1)
		}
		return s.CostPerAccepted.High
	}
	slices.SortStableFunc(paid, func(a, b *tadav1.ModelScore) int { return cmp.Compare(high(a), high(b)) })
	r.ByCost = models(paid)
	r.CostClose = paid[1].CostPerAccepted.Low < high(paid[0])
	return r
}

func models(scores []*tadav1.ModelScore) (names []string) {
	for _, s := range scores {
		names = append(names, label(s))
	}
	return names
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

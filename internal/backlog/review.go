package backlog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/runcontrol"
)

// The review policies say which changes tada's reviewer looks at (ADR-0039).
const (
	ReviewNever    = "never"
	ReviewHighRisk = "high_risk" // if the risk tier of the change is high
	ReviewAlways   = "always"
	// ReviewByHand: a person looks at the change with their own assistant. Only an
	// item can have it. The change waits for them in every mode.
	ReviewByHand = "by_hand"
)

// policies of a repository, the strictest last.
var policies = []string{ReviewNever, ReviewHighRisk, ReviewAlways}

// The most rules of a repository.
const mostRules = 50

// ReviewRule is the policy for a type of work or for a label: one of the two.
type ReviewRule struct {
	Type   string `json:"type,omitempty"`
	Label  string `json:"label,omitempty"`
	Policy string `json:"policy"`
}

func (r ReviewRule) name() string {
	if r.Type != "" {
		return "type " + r.Type
	}
	return "label " + r.Label
}

// Review is the policy that counts, and what decided it: "item", "repository", or
// the name of a rule.
type Review struct{ Policy, From string }

// fromItem is From if somebody chose the policy for the item itself.
const fromItem = "item"

func knownPolicy(policy string, byHand bool) error {
	known := policies
	if byHand {
		known = append(slices.Clone(policies), ReviewByHand)
	}
	if !slices.Contains(known, policy) {
		return refuse(ErrInvalid, "there is no review policy %q: use %s", policy, strings.Join(known, ", "))
	}
	return nil
}

// KnownReview checks a policy that a person chooses for one run.
func KnownReview(policy string) error { return knownPolicy(policy, true) }

// checkRules returns the rules as they are stored.
func checkRules(rules []ReviewRule) ([]byte, error) {
	if len(rules) > mostRules {
		return nil, refuse(ErrInvalid, "at most %d rules for the review", mostRules)
	}
	stored := []ReviewRule{} // null is no array
	for _, r := range rules {
		r.Label = strings.TrimSpace(r.Label)
		switch {
		case (r.Type == "") == (r.Label == ""):
			return nil, refuse(ErrInvalid, "a rule for the review is for a type of work or for a label")
		case r.Type != "" && !slices.Contains(workTypes, r.Type):
			return nil, refuse(ErrInvalid, "there is no type of work %q: use %s", r.Type, strings.Join(workTypes, ", "))
		case slices.ContainsFunc(stored, func(s ReviewRule) bool { return s.name() == r.name() }):
			return nil, refuse(ErrInvalid, "there are two rules for the %s", r.name())
		}
		if r.Label != "" {
			if err := text("label", r.Label, 4000, true); err != nil {
				return nil, err
			}
		}
		if err := knownPolicy(r.Policy, false); err != nil {
			return nil, err
		}
		stored = append(stored, r)
	}
	return json.Marshal(stored)
}

func storedRules(data []byte) (rules []ReviewRule, err error) {
	if err := json.Unmarshal(data, &rules); err != nil {
		return nil, fmt.Errorf("the rules for the review: %w", err)
	}
	return rules, nil
}

// ruled is what a repository says about work of a type with these labels: the
// strictest of the rules that match, or else its default.
func ruled(standard string, rules []ReviewRule, workType string, labels []string) Review {
	found := Review{Policy: standard, From: "repository"}
	matched := false
	for _, r := range rules {
		if r.Type != "" && r.Type != workType || r.Label != "" && !slices.Contains(labels, r.Label) {
			continue
		}
		if !matched || slices.Index(policies, r.Policy) > slices.Index(policies, found.Policy) {
			found, matched = Review{Policy: r.Policy, From: r.name()}, true
		}
	}
	return found
}

// ReviewOf returns the policy for work of a type on an item. What somebody chose
// for the item comes first. A released item keeps what the repository said at its
// release, so a label that changes afterwards takes no review away.
func ReviewOf(ctx context.Context, q *db.Queries, item pgtype.UUID, workType string) (Review, error) {
	row, err := q.GetReviewSettings(ctx, item)
	if err != nil {
		return Review{}, err
	}
	switch {
	case row.Chosen != "":
		return Review{Policy: row.Chosen, From: fromItem}, nil
	case row.Released && row.ReleaseReview != "":
		return Review{Policy: row.ReleaseReview, From: row.ReleaseReviewFrom}, nil
	}
	return ofRepository(row, workType)
}

func ofRepository(row db.GetReviewSettingsRow, workType string) (Review, error) {
	rules, err := storedRules(row.ReviewRules)
	if err != nil {
		return Review{}, err
	}
	return ruled(row.ReviewPolicy, rules, workType, row.Labels), nil
}

// releaseReview stores the choice of the person who releases an item, if they made
// one, and what the repository says now.
func (b Backlog) releaseReview(ctx context.Context, q *db.Queries, a Actor, item db.WorkItem, workType, chosen string, startSettings []byte) (Review, error) {
	if chosen != "" && chosen != item.ReviewPolicy.String {
		if err := chooseReview(ctx, q, a, item.ID, item.ReviewPolicy.String, chosen); err != nil {
			return Review{}, err
		}
	}
	row, err := q.GetReviewSettings(ctx, item.ID)
	if err != nil {
		return Review{}, err
	}
	of, err := ofRepository(row, workType)
	if err != nil {
		return Review{}, err
	}
	if err := q.SetReviewOfRelease(ctx, db.SetReviewOfReleaseParams{ID: item.ID, Policy: of.Policy, DecidedBy: of.From}); err != nil {
		return Review{}, err
	}
	if row.Chosen != "" {
		of = Review{Policy: row.Chosen, From: fromItem}
	}
	// Now, and not at the start of a run that nobody watches.
	if b.Reviewable != nil && len(startSettings) > 0 && of.Policy != ReviewNever && of.Policy != ReviewByHand {
		if err := b.Reviewable(ctx, q, item.RepositoryID, startSettings); err != nil {
			return of, refuse(ErrRefused, "its review policy is %s (%s), but no reviewer can look at its change: %s", of.Policy, of.From, err)
		}
	}
	return of, nil
}

// reviews is what the repository says about an item for each type of work.
func reviews(ctx context.Context, q *db.Queries, item uuid.UUID, types []string) (map[string]Review, error) {
	row, err := q.GetReviewSettings(ctx, pg.UUID(item))
	if err != nil {
		return nil, err
	}
	all := map[string]Review{}
	for _, workType := range types {
		if all[workType], err = ofRepository(row, workType); err != nil {
			return nil, err
		}
	}
	return all, nil
}

// FollowRepository as a choice for an item takes the choice back.
const FollowRepository = "repository"

// chooseReview stores a choice for an item. now is the policy that counts, or empty
// if it does not matter who chooses. Only a person who may release items makes it
// less strict, or decides that somebody looks by hand.
func chooseReview(ctx context.Context, q *db.Queries, a Actor, item pgtype.UUID, now, policy string) error {
	if policy == FollowRepository {
		policy = ""
	} else if err := knownPolicy(policy, true); err != nil {
		return err
	}
	stricter := slices.Contains(policies, now) && slices.Index(policies, policy) > slices.Index(policies, now)
	if !stricter {
		if err := a.decides(auth.ReleaseItem); err != nil {
			return err
		}
	}
	return q.SetReviewOfItem(ctx, db.SetReviewOfItemParams{ID: item, Policy: policy})
}

// ChangeReview chooses the review policy of one item, and of the run that works on
// it, or takes the choice back with FollowRepository. For a run it counts until its
// gates have passed. asking.OnlyStricter is for the assistant of a person: it refuses
// everything that is not stricter than now, whoever asks.
func (b Backlog) ChangeReview(ctx context.Context, a Actor, repository uuid.UUID, one Choice, policy string, asking Asking) (id uuid.UUID, err error) {
	if err := a.may(auth.ChangeBacklog); err != nil {
		return id, err
	}
	// The controls before the backlog, as every other change of a run.
	err = runcontrol.Alone(ctx, b.Pool, func(q *db.Queries) error {
		return b.writeIn(ctx, q, a, repository, func(db.Backlog) error {
			found, err := byNumber(ctx, q, pg.UUID(repository), one.Number)
			if err != nil {
				return err
			}
			id = found.Bytes
			return b.changeReview(ctx, q, a, found, one.Version, policy, asking)
		})
	})
	return id, explain(err)
}

func (b Backlog) changeReview(ctx context.Context, q *db.Queries, a Actor, id pgtype.UUID, version int32, policy string, asking Asking) error {
	item, err := lockVersion(ctx, q, id, version)
	if err != nil {
		return err
	}
	if item.State == Done || item.State == Declined {
		return refuse(ErrRefused, "%s is %s", item.Number, item.State)
	}
	run, err := q.GetActiveRunOfItem(ctx, id)
	works := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if !works && item.State == InProgress {
		return refuse(ErrRefused, "the run on %s has ended, so its review policy counts nowhere any more: decide about its change", item.Number)
	}
	if run.IsRound {
		return refuse(ErrRefused, "somebody asked for a review of the change of %s, and it goes on now: decide when its run has ended", item.Number)
	}
	workType := item.ReleaseType.String
	if works {
		workType = run.WorkType.String
	}
	if a.kind == assistant || asking.ForAssistant {
		askers, err := AskersOf(ctx, q, id, workType)
		if err != nil {
			return err
		}
		if err := askers.Allow(); err != nil {
			return err
		}
	}
	now, err := ReviewOf(ctx, q, id, workType)
	if err != nil {
		return err
	}
	if works && run.Mode != "" {
		// A run from before the policies always gets its review.
		now.Policy = cmp.Or(run.ReviewPolicy, ReviewAlways)
	}
	if asking.OnlyStricter && (!slices.Contains(policies, policy) || slices.Index(policies, policy) <= slices.Index(policies, now.Policy) || now.Policy == ReviewByHand) {
		return refuse(ErrForbidden, "%s has the review policy %s, and %s is not stricter: a person chooses that on the page of the item", item.Number, now.Policy, policy)
	}
	if err := chooseReview(ctx, q, a, id, now.Policy, policy); err != nil {
		return err
	}
	next, err := ReviewOf(ctx, q, id, workType)
	if err != nil {
		return err
	}
	if works && run.ReviewSkipped && next.Policy != now.Policy {
		return refuse(ErrRefused, "the gates of the run on %s have passed, and it ends without a review: its policy was %s. Decide about its change", item.Number, now.Policy)
	}
	about := map[string]any{"number": item.Number, "from": now.Policy, "to": next.Policy, "decided_by": next.From}
	if works && run.Mode != "" { // a run that only plans has none
		if b.Reviewable != nil && next.Policy != ReviewNever && next.Policy != ReviewByHand {
			if err := b.Reviewable(ctx, q, item.RepositoryID, run.Settings); err != nil {
				return refuse(ErrRefused, "no reviewer can look at the change of %s: %s", item.Number, err)
			}
		}
		if err := q.SetReviewOfRun(ctx, db.SetReviewOfRunParams{ID: run.ID, Policy: next.Policy, DecidedBy: next.From}); err != nil {
			return err
		}
		about["run"] = uuid.UUID(run.ID.Bytes)
	}
	return b.audit(ctx, q, a, "work_item.review_changed", item.RepositoryID, id, about)
}

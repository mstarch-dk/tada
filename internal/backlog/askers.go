package backlog

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// Who may ask tada for a review (ADR-0039): a stricter policy before or during the
// work, or a round of a review afterwards. An agent of tada never may.
const (
	AskersPerson    = "person"
	AskersAssistant = "assistant" // also the assistant of a person
)

// FollowInstallation as a choice for a repository takes the choice back.
const FollowInstallation = "installation"

// AskerRule says it for a type of work. There are none for labels, because an
// assistant can change those at any time.
type AskerRule struct {
	Type   string `json:"type"`
	Askers string `json:"askers"`
}

// Asking says what a client may not do although its person may.
type Asking struct {
	OnlyStricter bool // no way back to fewer reviews
	ForAssistant bool // an assistant uses the login of its person
}

// Askers is who may ask, and what decided it: "item", "type <type>", "repository" or
// "installation".
type Askers struct{ Who, From string }

// KnownAskers checks a value of the setting.
func KnownAskers(askers string) error {
	if askers != AskersPerson && askers != AskersAssistant {
		return refuse(ErrInvalid, "%q cannot ask for a review: use %s or %s", askers, AskersPerson, AskersAssistant)
	}
	return nil
}

// checkAskerRules returns the rules as they are stored.
func checkAskerRules(rules []AskerRule) ([]byte, error) {
	stored := []AskerRule{} // null is no array
	for _, r := range rules {
		switch {
		case !slices.Contains(workTypes, r.Type):
			return nil, refuse(ErrInvalid, "there is no type of work %q: use %s", r.Type, strings.Join(workTypes, ", "))
		case slices.ContainsFunc(stored, func(s AskerRule) bool { return s.Type == r.Type }):
			return nil, refuse(ErrInvalid, "there are two rules for who may ask for a review of the type %s", r.Type)
		}
		if err := KnownAskers(r.Askers); err != nil {
			return nil, err
		}
		stored = append(stored, r)
	}
	return json.Marshal(stored)
}

func storedAskerRules(data []byte) (rules []AskerRule, err error) {
	if err := json.Unmarshal(data, &rules); err != nil {
		return nil, fmt.Errorf("the rules for who may ask for a review: %w", err)
	}
	return rules, nil
}

// askersOf says who may ask for a review of an item. workType is the one that a
// person confirmed, for a release or a run. Without one, an assistant may only ask
// if it may for every type: it can change the type of the item itself.
func askersOf(row db.GetReviewSettingsRow, workType string) (Askers, error) {
	if row.ItemAskers != "" {
		return Askers{row.ItemAskers, fromItem}, nil
	}
	rules, err := storedAskerRules(row.ReviewAskerRules)
	if err != nil {
		return Askers{}, err
	}
	other := Askers{row.RepositoryAskers, "repository"}
	if other.Who == "" {
		other = Askers{row.ReviewAskers, "installation"}
	}
	of := func(workType string) Askers {
		if at := slices.IndexFunc(rules, func(r AskerRule) bool { return r.Type == workType }); at >= 0 {
			return Askers{rules[at].Askers, "type " + workType}
		}
		return other
	}
	if workType != "" {
		return of(workType), nil
	}
	for _, one := range workTypes {
		if found := of(one); found.Who != AskersAssistant {
			return found, nil
		}
	}
	return of(""), nil
}

// AskersOf returns who may ask for a review of the work of a run on an item. Work
// without a type has the one of no rule.
func AskersOf(ctx context.Context, q *db.Queries, item pgtype.UUID, workType string) (Askers, error) {
	row, err := q.GetReviewSettings(ctx, item)
	if err != nil {
		return Askers{}, err
	}
	return askersOf(row, workType)
}

// Allow refuses an assistant where only a person may ask, and says who changes that.
func (a Askers) Allow() error {
	if a.Who == AskersAssistant {
		return nil
	}
	return refuse(ErrForbidden, "only a person may ask for a review of this, and no assistant (decided by: %s). An operator can allow it for the item on its page, and an administrator for a type of work, the repository or the installation", a.From)
}

// ChangeAskers says for one item who may ask for a review, or takes that back with
// FollowRepository.
func (b Backlog) ChangeAskers(ctx context.Context, a Actor, repository uuid.UUID, one Choice, askers string) (id uuid.UUID, err error) {
	if err := a.decides(auth.ReleaseItem); err != nil {
		return id, err
	}
	if askers == FollowRepository {
		askers = ""
	} else if err := KnownAskers(askers); err != nil {
		return id, err
	}
	err = b.write(ctx, a, repository, func(q *db.Queries, _ db.Backlog) error {
		found, err := byNumber(ctx, q, pg.UUID(repository), one.Number)
		if err != nil {
			return err
		}
		id = found.Bytes
		item, err := lockVersion(ctx, q, found, one.Version)
		if err != nil {
			return err
		}
		if item.ReviewAskers.String == askers {
			return nil
		}
		if err := q.SetAskersOfItem(ctx, db.SetAskersOfItemParams{ID: found, Askers: askers}); err != nil {
			return err
		}
		return b.audit(ctx, q, a, "work_item.review_askers_changed", item.RepositoryID, found,
			map[string]any{"number": item.Number, "from": cmp.Or(item.ReviewAskers.String, FollowRepository), "to": cmp.Or(askers, FollowRepository)})
	})
	return id, err
}

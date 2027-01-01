package backlog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/redact"
)

// What a run gets about the earlier ones on its item. An earlier agent can have
// been misled, and everything that it or the repository wrote could steer the
// next one (T25). So the queries return only values that tada sets itself, and
// each becomes a fixed sentence here. The one text is that of a person.

// ClosedOnGitHub is why a change is withdrawn that a person did not want: closing
// is the rejection (ADR-0040). Every other reason of integrations is no judgement
// of the change.
const ClosedOnGitHub = "the pull request was closed on GitHub without a merge"

// Rejected begins the reason of a change that a person rejected in tada, also
// after an approval.
const Rejected = "rejected: "

// gateWords says what each check of internal/gates looks at. A definition can give
// a gate any name, so one that is not here gets no name.
var gateWords = map[string]string{
	"changed_files":   "the files that a change may touch",
	"secrets":         "no secret in the change",
	"dependencies":    "the new packages",
	"test_integrity":  "no test is removed, skipped or loosened",
	"build":           "the build",
	"lint":            "the linters",
	"tests":           "the tests",
	"reproduction":    "a new test that fails without the change and passes with it",
	"existing_tests":  "the tests of main with the new code",
	"changed_lines":   "the size of the change",
	"only_tests":      "only tests are changed",
	"unchanged_tests": "the tests of main stay as they are",
	"criteria":        "a test for each acceptance criterion",
}

const otherGate = "another check of this repository"

// earlier returns what the next run on an item gets about those before it, or
// nothing if there is none.
func earlier(ctx context.Context, q *db.Queries, item pgtype.UUID) (string, error) {
	var parts []string
	last, err := q.GetLastRunForAgent(ctx, db.GetLastRunForAgentParams{ItemID: item, Rejected: Rejected, Closed: ClosedOnGitHub})
	switch {
	case err == nil:
		failed, err := q.ListFailedGatesForAgent(ctx, last.ID)
		if err != nil {
			return "", err
		}
		parts = append(parts, lastRun(last, failed))
	case !errors.Is(err, pgx.ErrNoRows):
		return "", err
	}
	rejection, err := q.GetLastRejectionForAgent(ctx, db.GetLastRejectionForAgentParams{ItemID: item, Rejected: Rejected})
	switch {
	case err == nil:
		parts = append(parts, rejected(rejection, rejection.RunID == last.ID))
	case !errors.Is(err, pgx.ErrNoRows):
		return "", err
	}
	return strings.Join(parts, "\n\n"), nil
}

func lastRun(r db.GetLastRunForAgentRow, failed []db.ListFailedGatesForAgentRow) string {
	all := []string{"tada has worked on this item before. " + howItEnded(r)}
	for _, outcome := range []struct{ is, words string }{
		{"failed", "Its last checks failed here: "}, {"error", "These checks could not finish: "},
	} {
		var names []string
		for _, g := range failed {
			name, known := gateWords[g.Gate]
			if !known {
				name = otherGate
			}
			if g.Outcome == outcome.is && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			all = append(all, outcome.words+strings.Join(names, "; ")+".")
		}
	}
	if r.Review == "blocked" {
		all = append(all, "The reviewer had a finding against the change that was not resolved.")
	}
	return strings.Join(all, " ")
}

func howItEnded(r db.GetLastRunForAgentRow) string {
	switch r.Change {
	case "merged":
		return "The change of the last run was merged."
	case "rejected":
		return "A person rejected the change of the last run."
	case "closed":
		return "The pull request of the last run was closed on GitHub without a merge. tada knows no reason."
	case "withdrawn":
		return "tada took the change of the last run back."
	}
	switch r.EndKind {
	case "question":
		return "The last run ended because it needed an answer of a person."
	case "split":
		return "The last run ended without a change, and proposed to split the item."
	case "not_needed":
		return "The last run ended without a change, and said that there is nothing to do."
	case "draft":
		return "The last run left a change that it could not finish."
	}
	switch {
	case r.Status == "stopped", r.AgentEnd == "interrupted" && r.Status == "failed":
		return "The last run was stopped before it was done."
	case r.Status == "failed" && r.AgentEnd == "over_limit":
		return "The last run failed: its agent reached a limit of time, steps or cost."
	case r.TooHard:
		return "The last run failed: its result was not good enough, or it cost too much."
	case r.Status == "failed":
		return "The last run failed, and left no change."
	}
	return "The last run made a change, and it is not merged."
}

func rejected(r db.GetLastRejectionForAgentRow, last bool) string {
	which := "the change of an earlier run"
	if last {
		which = "that change"
	}
	if r.Hidden {
		return fmt.Sprintf("A person wrote down why they rejected %s. The reason is not here, because agents get only public texts in this repository.", which)
	}
	about := ""
	if r.Older {
		about = " The item had another text then, so the reason may not fit any more."
	}
	return fmt.Sprintf("Why a person rejected %s, in their words.%s The reason:\n\n%s", which, about, first(redact.Text(r.Reason, nil)))
}

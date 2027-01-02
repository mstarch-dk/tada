package promotion

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/pg"
)

func TestPullRequestText(t *testing.T) {
	run := uuid.New()
	c := Change{
		ID: pg.UUID(run), ItemNumber: "MR-12", Title: "Totals\nare\u202e wrong " + strings.Repeat("x", 300), StagingTree: pgtype.Text{String: "abc", Valid: true},
		Results: []db.ListResultsForTreeRow{{Gate: "tests", Outcome: "passed"}, {Gate: "lint", Outcome: "failed"}, {Gate: "existing_tests", Outcome: "quarantined"}, {Gate: "changed_lines", Outcome: "warned"}},
	}
	title, body := pullRequest(c)
	require.True(t, strings.HasPrefix(title, "tada: Totals are wrong xxx"), title)
	require.Len(t, []rune(title), 214)
	require.True(t, strings.HasSuffix(title, "… (MR-12)"), title)
	require.Contains(t, body, "| Item | MR-12 |")
	require.Empty(t, itemLines(body), "the merge finishes the item of tada, and not a line")
	require.Contains(t, body, run.String())
	require.Contains(t, body, "`abc`")
	require.Contains(t, body, "| Passed in tada | `tests` |")
	require.Contains(t, body, "unstable failed | `existing_tests` |")
	require.Contains(t, body, "| Only warned, so look at it | `changed_lines` |")
	require.NotContains(t, body, "Look first")
	c.Results = append(c.Results, db.ListResultsForTreeRow{Gate: "test_integrity", Outcome: "passed",
		Summary: "Existing tests that changed because the plan names a criterion for them (1): a_test.go::Test`A. Nobody has checked that the criterion asks for it. No other"})
	_, body = pullRequest(c)
	require.Contains(t, body, "asks for it: `(1): a_test.go::Test'A`\n\n| | |")
	c.Results[4].Summary = "Names that changed in the product, and with it in the tests (1): Price → Cost. Nothing else that these tests had differs. No other"
	_, body = pullRequest(c)
	require.NotContains(t, body, "Look first")
	require.Contains(t, body, "in its tests: `(1): Price → Cost`\n\n| | |")
	require.NotContains(t, body, "accepted this change")
	c.Results[4] = db.ListResultsForTreeRow{Gate: "test_integrity", Outcome: "warned", Summary: "No other. These test files of main changed, and tada cannot tell the tests in them apart, so a person has to look at them (1): a.te`st.ts (deleted). Nobody has checked whether a test is weaker or gone. The environment"}
	_, body = pullRequest(c)
	require.Contains(t, body, "Look first at these test files of the product.")
	require.Contains(t, body, "weaker or gone: `(1): a.te'st.ts (deleted)`\n\n| | |")
	require.True(t, c.unreadTests(), "also without a record of what it had to show")
	c.Open = []string{"lint", "reproduction"}
	_, body = pullRequest(c)
	require.Contains(t, body, "failed:** `lint`, `reproduction`. Reason of the approver: `the approver has to give one`")
	c.Approval = &db.GetApprovalRow{Reason: pgtype.Text{String: "ok` @mona fixes #12, closes GH-13 and\nCompletes: MR-12\n<img src=x> https://evil.example/x acme/a#9", Valid: true}}
	_, body = pullRequest(c)
	require.Contains(t, body, "Reason of the approver: `ok' (at) mona fixes no. 12, closes GH 13 and Completes: MR 12 (img src=x) https: evil.example/x acme/ano. 9`\n")
	require.Empty(t, itemLines(body))
	require.NotContains(t, body, "criteria of the item")
	c.Results[4] = db.ListResultsForTreeRow{Gate: "dependencies", Outcome: "passed", Summary: "1 new or changed packages: npm x 1.0.0 (new, MIT)."}
	_, body = pullRequest(c)
	require.NotContains(t, body, "new versions of packages")
	c.Results[4].Summary = "Newer than this repository wants, and let through because they repair a known vulnerability of the version on main that no older version repairs (1): npm x 1.0.1 (GHSA`-1). Look at them first. 1 new"
	_, body = pullRequest(c)
	require.Contains(t, body, "Look first at these new versions of packages.")
	require.Contains(t, body, "no older version does: `(1): npm x 1.0.1 (GHSA'-1)`\n")
	c.Results[4] = db.ListResultsForTreeRow{Gate: "criteria", Outcome: "warned",
		Summary: "Acceptance criteria with a test that passed: 1, 3. Without one: 2.\n2: The plan does not name it. @everyone closes #1"}
	_, body = pullRequest(c)
	require.Contains(t, body, "**No test shows these acceptance criteria of the item: 2.** The approver confirmed")
	require.Contains(t, body, "| Acceptance criteria with a test that passed | 1, 3 |")
	require.NotContains(t, body, "@everyone")
	require.Contains(t, whoTook("auto"), "Nobody confirmed")
	branch := Branch(run, "MR-12.3")
	require.Equal(t, "tada/MR-12.3-"+run.String(), branch)
	require.NoError(t, gitclone.CheckBranch(branch))
	for _, message := range []string{commitMessage(run, "MR-12.3"), "Change of tada run " + run.String()} {
		require.Equal(t, run.String(), tadaCommit.FindStringSubmatch(message)[1], "also the messages from before the number")
	}
	require.Nil(t, tadaCommit.FindStringSubmatch(commitMessage(run, "MR-12")+"\n\nmore"))
}

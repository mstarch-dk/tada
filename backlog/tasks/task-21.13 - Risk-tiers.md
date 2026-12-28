---
id: TASK-21.13
title: Risk tiers
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:36Z'
updated_date: '2026-12-28T15:12:34Z'
field_updated_at:
  status: '2026-12-28T15:12:28.452Z'
  assignee: '2026-12-28T13:13:33.122Z'
  content: '2026-12-28T15:12:34.962Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - plans/01-platform-plan-v3.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
modified_files:
  - definitions/pipelines/work.yaml
  - definitions/pipelines/bugfix.yaml
  - internal/gates/tier.go
  - internal/gates/rule/tier.go
  - internal/promotion/tier.go
  - internal/bugfix/review.go
  - db/migrations/00057_risk_tier.sql
parent_task_id: TASK-21
priority: low
type: feature
ordinal: 67130
workflow_history:
  - at: '2026-12-22T07:39:36Z'
    status: To Do
  - at: '2026-12-28T13:13:33Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T14:13:52Z'
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-28T15:12:28Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Not every change needs the same attention. Plan v3 section 6.2 gives each change a tier from path and diff rules. ADR-0039 uses it to ask for more reviewers. ADR-0040 decides that a person always merges on GitHub, so no tier skips that; in auto there is no approval in tada that a tier could require.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Each change gets a tier, docs/test-only, low, medium or high, from rules in a definition
- [x] #2 The tier and the rule that set it are shown to the approver and on the pull request
- [x] #3 A tier can require another reviewer and never takes a check away
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
One pull request, one commit for each part.

A. Rules in the definition of a pipeline: an optional field `tiers` in `bugfix` and `work`, and no new kind of definition. A rule has a name, a tier, and either a CEL expression over what tada measured (`change`) or a list of paths. `another_review` names the tiers that a second reviewer must look at. The validator refuses a rule that cannot work, and `another_review` in a pipeline without a reviewer.
B. internal/gates works out the tier after the gates, for exactly the tree that it judged, from the changed files and the typed results. The highest tier that matches wins. No match, a rule that cannot be evaluated, a missing measurement or no rules: high. No text or plan of an agent, and not the type of the item, is an input.
C. Another reviewer is a second, independent look by the reviewer agent in a new sandbox, after the first one passed. It never is a person, so mode auto gets no new stop. A finding that blocks is a failed try. The cautious answer of the two counts. Without a usable second review the change is not finished: a draft in auto and plan, an approval with a reason in manual. The limits per run stay.
D. The tier is stored with the change (runs.tier, migration 00057) and shown first on the page, in tada review and on the pull request, with the rule. Never takes a check away: the tier is no input of the selection of gates or of the fixed minimum. Tests with hostile definitions show it.
E. Docs, diagrams, threat model. ADR-0039 gets a proposal for the owner and no change before the yes. Runs and histories from before have no tier and go on as they are.

Tests: unit tests of the rules, of the validator, of the workflow with one and two reviews and of the promotion; whole runs with the fake model; web and command line; replay of the recorded histories. Then make check once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: no longer needed before 21.23. The criterion that no tier skips the approval of a person is dropped, because the mode decides about that.

2026-12-28, choices and their reasons:
- **The rules are the field `tiers` of a pipeline definition,** and no new kind of definition. ADR-0030 with its five kinds stays true, a run keeps its own rules in its workflow history, and on the pilot they come with the signed version of the pipelines.
- **Only measured numbers and names are inputs.** Not the plan, the item or its type. So nobody can talk a change into a lower tier.
- **High is the answer to every doubt:** no rules, no match, a rule that ends with an error, changed_files not passed, test_integrity without a result.
- **Another reviewer is the same reviewer again,** in a new sandbox, after the first one passed and without its findings. Not a person: mode auto would get a stop. Not another model: ADR-0043 has one model for each role. It is the same model, so both can miss the same fault. The limits of a run stay as they are; if they end the second review, it counts as missing.
- **A missing second review** is a draft in auto and plan, and an approval with a reason in manual (`reviewer:second`, a new name, so that a yes to it is no yes to `reviewer:missing`).
- **Two reviews are put together with care:** all findings, and the answer that doubts counts.
- **The tier belongs to one tree** (`runs.tier`, migration 00057). One of another tree is not shown and stops the change. In the prepared row it is only in the report of the gates.
- **Never takes a check away:** the tier is worked out after the gates, a rule `when` cannot read it, the schema has no field for it, and `judge` of the promotion does not get it.
- **Older runs and definitions:** a run from before has no tier and shows none. A definition without rules makes each change high and asks for no second review. The recorded histories still replay.
- **The pilot:** its runs use the definitions in the binary, so the rules come with the next update of tada. Afterwards the owner copies `pipelines` into `platform-config` and signs, as docs/runbooks/platform-config.md says. In that order: an older tada refuses the new field. Nothing was changed there.
- **Starting values:** 50 and 400 lines, 5 files and the list of names. 400 is from ADR-0006.

Shown by:
- Criterion 1: TestTierOf, TestShippedTiers and TestTierOfAgent in internal/gates; TestWork and TestHighTier lead whole runs with a fake agent and the real gates to low, docs_test_only and high.
- Criterion 2: TestWork and TestHighTier (what the page gets, and the text of the pull request), TestPrintTier (tada review), App.test.tsx (the page, in a test and not in a real browser).
- Criterion 3: TestAnotherReview and TestHighTier for the second review; TestGates with rules that call everything harmless, TestBroken with fields that would take something away, TestJudgeSecondReview and TestWhatApplied for the promotion.
make check: on 5a27acfa all suites but migrations-test passed. That test did not know the new column; repaired, and it passed on 28291b4d. Also make kill-test RUN=TestKillReview. Not run: the rest of kill-test, and kind-e2e.
Open: the owner's yes to the new text of ADR-0039, which stands in the pull request. The ADR is not changed yet.

2026-12-28: the owner accepted the new text of ADR-0039 ("go ahead with wording", passed on by the session that started this one). The ADR is changed in pull request 197, with exactly the three proposed changes. Nothing is open any more but the merge.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Each change gets a tier from rules in the pipeline definition and from what tada measured: documentation or tests only, low, medium or high. What it cannot measure is high. The tier and its rule are on the page of the run, in tada review and on the pull request. In work, a high tier asks for a second review in a new sandbox; bugfix has no reviewer, so there it only informs. No check is taken away. ADR-0039 is updated. Merged with #197. make check passed over 5a27acfa and 28291b4d; kind-e2e and most of kill-test were not run, no real model has used it, and the page was not looked at in a browser. On the pilot, update tada before signing the new definitions.
<!-- SECTION:FINAL_SUMMARY:END -->

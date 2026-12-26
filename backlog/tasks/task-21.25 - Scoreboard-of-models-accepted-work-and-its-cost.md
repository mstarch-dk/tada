---
id: TASK-21.25
title: 'Scoreboard of models: accepted work and its cost'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:44Z'
updated_date: '2026-12-26T09:22:40Z'
field_updated_at:
  status: '2026-12-26T09:22:40.730Z'
  assignee: '2026-12-26T08:28:23.839Z'
  labels: '2026-12-23T20:38:48.814Z'
  content: '2026-12-26T09:12:18.784Z'
labels:
  - phase-2
  - eval
milestone: m-2
dependencies:
  - TASK-21.22
  - TASK-21.30
references:
  - docs/research/success-criteria.md
  - docs/user-stories.md
  - docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67250
workflow_history:
  - at: '2026-12-22T07:39:44Z'
    status: To Do
  - at: '2026-12-26T08:28:23Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T09:12:18Z'
    checked: {ac: [1, 2, 3, 4, 5, 6, 7, 8]}
  - at: '2026-12-26T09:22:40Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner on 2026-12-23: "Tada cannot solve an llm being bad, and tada won't contribute much apart from tooling, controls, gates and security. what is more important perhaps is to keep track of which models were used for which work, how much work ended up accepted, and thereby which models have scored the best (absolutely and in € terms). this way, the metrics can serve as a mechanism for steering model choice".

Most of the data exists: model_calls (cost, from model-gateway), run_manifests (model of each step), promotions and outcome_metrics (merged, reverted). tada outcomes shows only the revert rate. The columns code_edited and owner_minutes of outcome_metrics exist, and nothing fills them.

A limit that the page has to say: models get different items, so easy work flatters one of them. 21.28 [Comparison] gives the same items to each model.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 For each model and role it shows the items that it worked on: merged unchanged, merged after a person changed the code, closed, not finished, and reverted later
- [x] #2 It shows the cost and the time for each accepted item, with failed runs, further tries and reviews in the cost
- [x] #3 An accepted change counts for the model of the implementer; a model that failed on an item before another one succeeded keeps its failure and its cost
- [x] #4 What tada, a provider or the environment caused (21.22) stands apart and does not count against a model
- [x] #5 The results are split by type of work, with the number of items and an interval behind each figure; too few items give no ranking
- [x] #6 integrations records whether a person changed the code before the merge
- [x] #7 Runs with a script or a recording instead of a model do not count
- [x] #8 A command and a page show it; it informs the owner and never changes a model by itself
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
**Approach.** No migration: `outcome_metrics.code_edited` exists, and everything else can be worked out from what is stored. One query returns the facts of each run; plain Go code decides and counts, so that made-up cases test it.

1. **Record edits (`internal/promotion/edits.go`, in `integrations`).** The hourly look at the product compares what the merge put on `main` with what the approved change alone gives on the same `main` (a three-way merge). Equal: nobody changed the code, also after "Update branch", and after a merge commit, a squash or a rebase. Different, or a conflict that somebody had to solve: edited. What cannot be compared stays unknown. The flow of promotion does not change, and older merges are filled in as well. Tests on the two Forgejos of `make promotion-test`.
2. **Scoreboard (`internal/scoreboard`, a service of its own in `api`).** The unit is one item for one model in one role and type of work, judged only by the runs of that model.
   - Results: merged unchanged, merged after an edit, merged but not known, reverted, closed, not finished; apart from these: open, ended without a change for a good reason, cause not known yet, and not because of the model.
   - Causes come from `run_classes`. Only a settled class frees a model.
   - Fake and replayed runs are left out.
   - Cost and time for each accepted item, with intervals. Ranking only among implementers of one type of work, with at least 10 items each.
3. **`tada scoreboard`** and the page **Models** (`/models`), with the warning that models get different items.
4. **Documentation**: commands, guide of administrators on models, routine, user stories, capabilities, architecture (services, promotion, pipeline), README of the package, rules of `dev/affected`, `make scoreboard-test`.
5. Draft pull request at the first commit, one `make check`, then ready.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: 21.23 is now the general pipeline of ADR-0039, so that is what this measures.

2026-12-23: rewritten on the decision of the owner. Before, this was the decision about phase 2: tada against one review by a second model on the replay set. That question is dropped, with 21.2.

2026-12-26: the comparison of edits takes the main from before the merge from the commits themselves, because the first parent is tada's own commit when an updated branch goes to main as it is. A test on the stand-in found this. No migration was needed.

2026-12-26: how each criterion was seen met, all with made-up data and stand-ins, none with a run of a real model. #1 TestEndOf, TestWorkOfModels (Postgres). #2 TestFurtherTries, TestWorkOfModels. #3 TestTwoModelsOnOneItem. #4 TestEndOf, TestWorkOfModels (a failure of the provider). #5 TestShare, TestRanking. #6 TestEdited (merge commit, squash and rebase; with and without Update branch and a commit of a person), TestEditedConflict and TestEditedUnknown, on the stand-in for GitHub. #7 TestNoRealModel. #8 TestPrintScoreboard, TestScoreboard, the tests of the page, and a picture of the page. make check passed on fe7f576.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada scoreboard and the page Models show for each model, role and type of work what was accepted and what an accepted item cost in money and time, with intervals, and a ranking only with enough items. integrations now records whether somebody changed the code between the approval and the merge. No migration, and the flow of promotion is as before. make check passed on fe7f576. Not seen with real runs or on GitHub itself: the board stays empty until a real model has worked on an item.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-26T08:28:24Z by @claude

> What is an accepted item?

Answered 2026-12-26T08:28:25Z by @claude

> Default: merged and not reverted, with or without an edit by a person. Reverted includes a certain Caused-by, as in the revert rate (ADR-0018), but without the limit of 30 days. Reason: a change that had to be taken back is no accepted work. The owner can change it.

### Q2

Asked 2026-12-26T08:28:26Z by @claude

> How is the time measured?

Answered 2026-12-26T08:28:26Z by @claude

> Default: the time in which the steps of the runs worked (agents, gates, reviews), added up. Waiting for a person or for a free place is not in it, because success-criteria.md found that the time to merge mostly shows waiting.

### Q3

Asked 2026-12-26T08:28:27Z by @claude

> How few items are too few for a ranking?

Answered 2026-12-26T08:28:28Z by @claude

> Default: fewer than 10 items with a result, for each model. Reason: below that, the 95 % interval of a share is wider than 50 points. A ranking also needs two such models for the same type of work. It is ordered by the lower end of the interval, so that luck with few items does not win.

### Q4

Asked 2026-12-26T08:28:29Z by @claude

> What if nobody has said yet why a run failed?

Answered 2026-12-26T08:28:30Z by @claude

> Default: it stays visible as 'cause not known yet', and the interval covers both possibilities. Its cost counts for the model until somebody frees it. Reason: neither blaming nor hiding would be honest, and most failures after three tries have no rule.

### Q5

Asked 2026-12-26T08:28:30Z by @claude

> What does accepted mean for a planner and a reviewer?

Answered 2026-12-26T08:28:31Z by @claude

> Default: for a planner, that a person approved the plan. For a reviewer, what became of the changes that it looked at, with only its own cost. Neither is ranked: the implementer decides more about the result of a review than the reviewer, and tada eval run measures reviewers on the same patches.
<!-- SECTION:QUESTIONS:END -->

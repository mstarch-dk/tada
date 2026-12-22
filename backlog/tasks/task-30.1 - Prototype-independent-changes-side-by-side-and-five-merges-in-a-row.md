---
id: TASK-30.1
title: 'Prototype: independent changes side by side, and five merges in a row'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T21:07:51Z'
updated_date: '2026-12-22T22:45:11Z'
field_updated_at:
  status: '2026-12-22T22:12:53.911Z'
  assignee: '2026-12-22T21:43:47.152Z'
  content: '2026-12-22T22:45:11.530Z'
labels:
  - git-layer
  - promotion
dependencies: []
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - docs/adr/0010-forgejo-as-staging-layer-with-github-as-product.md
modified_files:
  - dev/sidebyside/row.go
  - dev/sidebyside/world_test.go
  - dev/sidebyside/sitting_test.go
  - dev/sidebyside/losses_test.go
  - dev/sidebyside/forgejo_test.go
  - dev/sidebyside/README.md
  - docs/adr/0010-forgejo-as-staging-layer-with-github-as-product.md
  - dev/affected/rules.go
  - Makefile
  - GNUmakefile
  - .golangci.yml
  - dev/README.md
  - dev/sidebyside/plumbing_test.go
  - internal/gates/overhead_test.go
  - internal/gates/README.md
  - dev/sidebyside/candidate_test.go
parent_task_id: TASK-30
priority: high
type: spike
ordinal: 86000
workflow_history:
  - at: '2026-12-22T21:07:51Z'
    status: To Do
  - at: '2026-12-22T21:43:47Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T22:12:53Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Promotion is one change at a time per repository, because changes lie on top of each other in staging. Everything in this epic depends on changes that stand alone. After each merge the others have to be up to date and checked again, which may make the morning slow.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Five independent changes, each made and judged on main alone, are open at the same time on the local stand-in
- [x] #2 Five merges in a row are measured: waiting time, repeated gates and CI, with at least two ways compared
- [x] #3 A conflict between two of them, and a commit by a person in between, lose nothing
- [x] #4 ADR-0010 has a note with the chosen way, the new role of staging and what it costs
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. dev/sidebyside, apart from internal/promotion and internal/stagingsync, uses only internal/gitclone. No migration, no service.
2. Row: five changes, each on the main of the product alone; tada calculates and checks in advance what main will be after each merge in order. A gate result belongs to a tree, so it still counts when the merge gives exactly that tree.
3. A sitting of five merges on a simulated clock for gates (20 min, ADR-0040/0023), CI (8 min, assumed: one round of the readiness report) and reading (5 min, baseline). Git, pull requests, status checks, approvals and the rule on up-to-date branches are real, on plain git and on the Forgejo that stands in for GitHub.
4. Ways compared: update all after each merge; update only the next; prepared row; prepared row with CI in advance; one bundle; no up-to-date rule as lower bound. Cases: in order, one closed, a commit by a person in between.
5. Tests that nothing is lost: conflict of two changes, two changes that break only together, a commit by a person on main and on the branch of a pull request.
6. make side-by-side-test with a rule in dev/affected; dated proposal in ADR-0010; follow-up for the tasks of TASK-30 in the notes.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Result, 2026-12-22: chosen is a prepared row, with only the next pull request brought up to date after a merge. Five merges in order: 16 min of wait, 4 gates at night and none in the morning, 4 CI runs. Bringing all up to date: 1 h 36 min, 10 gates, 7 CI runs. Waits are simulated (gates 20 min, CI 8 min assumed, reading 5 min, look 1 min); git, pull requests, checks, approvals and refusals are real on the Forgejo stand-in. All ways and cases: dev/sidebyside/README.md.

What the follow-up tasks have to build for real, and what it replaces:
TASK-30.2 (the largest part):
- Runs start at product/main on Forgejo, a plain copy of the main of GitHub, instead of the tip of staging/main (StagingBranch and staging() in internal/bugfix). The end of a run no longer calls AddTested: its branch and tree are the delivery.
- A row in integrations instead of the row in staging/main: Add, AddTested, Sync, Ready, Prepare, replay, reset and history in internal/stagingsync go away, with docs/runbooks/repair-staging.md and staging-test. dev/sidebyside/row.go is the model.
- In internal/promotion/keeper.go, next and active follow one promotion per repository; they become a loop over the open ones, at most ten. compare and giveUp withdraw a change when main moves; now it is tested again. This needs a migration: the index one_promotion_at_a_time goes, and one active promotion for each run comes.
- Load in change.go and the constraint promotes_the_approved_tree demand an approval of the tree; both need the case of a repository with the permission of TASK-30.2.
- The row needs gates that tada starts by itself for a foreseen tree, after a run has ended, at night and after main moved. No code does this today: the gates run only inside a run. Results are found by tree and environment.
- An update on GitHub is a signed merge commit (GitHub.Sign takes two parents). SetBranch forces and would remove a commit of a person, so the update needs force false.
- Going over: finish or withdraw what waits in staging/main first.
TASK-30.3: the pull request says its place in the row, and why a change was left out (files in conflict, or the gate that failed together with which change). Drafts stay out of the row. A repair of a conflict by the agent, once.
TASK-30.4: manual keeps the approval in tada; it belongs to the tree of the change alone, so an update by tada must not end it.
Before 30.2: measure how long CI on market-radar takes. With 4 min nobody waits, with 15 min it is 44 min. If it hurts, CI in advance on the foreseen trees saves it, for the price that GitHub trusts a check of tada.

Also for TASK-30.2: the gates compare with a record of main (baselines by environment and tree, internal/gates/store.go), about 8 minutes for each new state. A foreseen main needs one too, unless the tests of the step before serve as it.

Correction after a question of the owner, 2026-12-22: the first numbers (16 min instead of 1 h 36 min, and 4 or 15 min of CI) used the test times of market-radar. They are only an example now. Measured costs of tada itself, for any project: up to 60 s until it notices a merge, about 1 s to read, calculate and push the update, and 8 s (runc) or 12 s (gVisor) in each round of gates besides the commands of the project. Wait for each merge after the first: look + tada + gates + CI when branches are updated afterwards, look + CI with the prepared row. For TASK-30.2: a shorter look while pull requests are open removes nearly all of the wait that tada causes. Evidence: TestPlumbing, TestFormula, TestOverhead.

Added on request of the owner, 2026-12-22: the branch candidate, the presumed main with all open changes that fit. For TASK-30.2: publish it on Forgejo after each change of the row (Candidate in dev/sidebyside/row.go); calculate it anew and never revert; no run starts there and nothing is promoted from it. It can later be the start for items that depend on an unmerged one. Evidence: the case the candidate, TestForgejo/staging and TestRevertLosesAChange.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A prototype in dev/sidebyside, apart from the promotion in use, has five independent changes open at once on the stand-in for GitHub and merges them in a row in six ways and four cases. Recommended: a prepared row. tada tests at night what main will be after each merge, and afterwards brings only the next pull request up to date. For any project, each merge after the first then waits for the look of tada and CI, and no longer for the gates; it needs 4 more rounds of gates at night for five changes.

Costs of tada itself, measured: up to 60 s until it notices a merge, about 1 s of plumbing, and 8 to 12 s in each round of gates.

Evidence: #1 and #2 TestForgejo, TestLocal, TestFormula, TestPlumbing, and TestOverhead in internal/gates. #3 the cases a conflict, two that break only together, a commit on main before the merge and a commit on the branch of a change. #4 the note of 2026-12-22 in ADR-0010, a proposal until the owner merges it.

Open: GitHub itself was not tried. If a change is closed or taken out of order, or a person commits to main, the results after it are lost. What the follow-up tasks build and replace is in the notes.
<!-- SECTION:FINAL_SUMMARY:END -->

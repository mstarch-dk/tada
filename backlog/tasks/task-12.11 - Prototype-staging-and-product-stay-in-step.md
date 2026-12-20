---
id: TASK-12.11
title: 'Prototype: staging and product stay in step'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:08:00Z'
labels:
  - phase-1
  - promotion
milestone: m-1
dependencies:
  - TASK-12.2
references:
  - docs/adr/0010-forgejo-as-staging-layer-with-github-as-product.md
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-12
priority: high
type: spike
ordinal: 52000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The two layers are the most distinctive idea of the plan and its most fragile (ADR-0010). People commit to GitHub while a change waits in staging, and Forgejo refuses a force push, so staging cannot simply be reset. It needs no agent, so it can start early. If it fails, ADR-0010 has to be reopened before promotion is built on it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A person's commit on the product during a promotion is not lost, and gate results of the old tree become invalid
- [x] #2 Merge commit, squash and rebase on the product all lead to a correct staging
- [x] #3 A conflict goes to a person, and the state of both sides stays readable
- [x] #4 It is recorded how staging is reset: a new commit, or lifting the rule for a moment
- [x] #5 A damaged staging branch can be repaired by following a written procedure, tried once
- [x] #6 The result is compared with the revisit triggers of ADR-0010, and the owner decides whether to go on
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Package internal/stagingsync, on a bare clone and without a checkout. Staging is calculated from two things: the product's main, and the list of changes that are not promoted yet. The list is read from the history of staging itself.
2. Reset is a new commit on top of staging, with the product's tree and the product's commit as second parent. The waiting changes follow, one commit each. One ordinary, atomic push, so no force push and no half result.
3. A change counts as merged because its pull request says so, never because of hashes. That covers merge commit, squash and rebase.
4. A conflict: the change leaves staging, and a branch conflict/<change>/<product commit> has both sides as parents and the markers in the files. The result names the files.
5. Ready() answers just before a promotion whether the tested tree is still the tree to promote.
6. Unit tests on local git repositories run in make test. make staging-test runs the scenarios of the acceptance criteria on two throwaway Forgejos and a Postgres, with the rules of dev/seed; the shared stack is not touched. It also measures what lifting the rule for a moment would mean.
7. docs/runbooks/repair-staging.md with plain git commands; the test runs the commands of the document itself.
8. ADR-0010, ADR-0016 (open point), promotion.md, protected paths.
9. Compare with the revisit triggers of ADR-0010. Criterion 6 stays open until the owner decides.
No migration, no service, no change to the compose stack or charts.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence, all from `make staging-test` on two throwaway Forgejos with the seeded rules, 2026-12-20:
- #1: "a person commits while a change waits", "... while the pull request is open", TestEvidence (real gate_results, approvals and promotions; the database refuses the new tree).
- #2: "merged with merge/squash/rebase", each also with a person's edits in the pull request and another commit on main.
- #3: "a conflict", TestEvidence. The change leaves staging, and a branch on Forgejo has both sides. The test sets the work item to needs_person; no service does that yet (TASK-12.10).
- #4: a new commit. ADR-0010, "Result of the prototype". TestResetWithForce shows that an agent could overwrite staging while the rule is lifted.
- #5: docs/runbooks/repair-staging.md. TestRunbook runs the commands of the document for wrong commits, a deleted branch, a rewritten branch and a new start. No person has followed it by hand yet.
- #6: the comparison is in ADR-0010. The decision of the owner is open.

For TASK-12.12 and TASK-12.16: promotion is in order, one change at a time for each repository; GitHub must require that a branch is up to date before the merge; nothing was tried on the real GitHub. The image of the service that runs this needs git 2.41 or newer.
For TASK-12.10: a caller that crashed after the push gets an empty result at the repeat, and must compare its list of changes with staging.

#6: the comparison with the revisit triggers is in ADR-0010. The owner decided on 2026-12-20 to go on with the two layers.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
author: @claude
created: 2026-12-20T08:35:00Z

---

Criterion 6 is open: the owner decides whether to go on with the two layers. The task stays In Progress until then.

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Staging on Forgejo and the product on GitHub can be kept in step; the owner decided to go on with ADR-0010.

The prototype internal/stagingsync calculates staging from the product's main and the changes that wait. A reset is a new commit, and no branch rule is lifted. A person's commit is kept and makes old gate results and approvals invalid. Merge commit, squash and rebase lead to a correct staging. A conflict leaves staging on a branch with both sides. docs/runbooks/repair-staging.md repairs a damaged branch.

Verified with make staging-test (two throwaway Forgejos and a Postgres), make test generate-check lint helm-lint, diagrams-check and secrets.

Not shown: the real GitHub, the flow in a service, large repositories, and a person following the repair by hand.

For later tasks: one promotion at a time for each repository; GitHub must require up-to-date branches before a merge (TASK-12.12, TASK-12.16); a person is told about a conflict only when TASK-12.10 is built.
<!-- SECTION:FINAL_SUMMARY:END -->

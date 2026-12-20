---
id: TASK-12.11
title: 'Prototype: staging and product stay in step'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T08:22:00Z'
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
- [ ] #1 A person's commit on the product during a promotion is not lost, and gate results of the old tree become invalid
- [ ] #2 Merge commit, squash and rebase on the product all lead to a correct staging
- [ ] #3 A conflict goes to a person, and the state of both sides stays readable
- [ ] #4 It is recorded how staging is reset: a new commit, or lifting the rule for a moment
- [ ] #5 A damaged staging branch can be repaired by following a written procedure, tried once
- [ ] #6 The result is compared with the revisit triggers of ADR-0010, and the owner decides whether to go on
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

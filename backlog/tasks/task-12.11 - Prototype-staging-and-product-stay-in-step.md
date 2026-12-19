---
id: TASK-12.11
title: 'Prototype: staging and product stay in step'
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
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

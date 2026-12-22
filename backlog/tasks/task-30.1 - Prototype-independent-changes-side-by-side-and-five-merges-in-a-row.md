---
id: TASK-30.1
title: 'Prototype: independent changes side by side, and five merges in a row'
status: To Do
assignee: []
created_date: '2026-12-22T21:07:51Z'
labels:
  - git-layer
  - promotion
dependencies: []
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - docs/adr/0010-forgejo-as-staging-layer-with-github-as-product.md
parent_task_id: TASK-30
priority: high
type: spike
ordinal: 86000
workflow_history:
  - at: '2026-12-22T21:07:51Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Promotion is one change at a time per repository, because changes lie on top of each other in staging. Everything in this epic depends on changes that stand alone. After each merge the others have to be up to date and checked again, which may make the morning slow.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Five independent changes, each made and judged on main alone, are open at the same time on the local stand-in
- [ ] #2 Five merges in a row are measured: waiting time, repeated gates and CI, with at least two ways compared
- [ ] #3 A conflict between two of them, and a commit by a person in between, lose nothing
- [ ] #4 ADR-0010 has a note with the chosen way, the new role of staging and what it costs
<!-- AC:END -->

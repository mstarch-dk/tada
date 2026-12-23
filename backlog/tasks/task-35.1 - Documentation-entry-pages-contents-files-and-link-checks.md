---
id: TASK-35.1
title: 'Documentation: entry pages, contents files and link checks'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-23T20:49:07Z'
labels:
  - documentation
dependencies: []
parent_task_id: TASK-35
priority: medium
type: docs
ordinal: 113000
workflow_history:
  - at: '2026-12-23T20:49:07Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The other parts need a frame to fill: one entry with a way for each audience, contents files in reading order over what exists, and checks that keep links and reachability right. Useful alone, because the existing documents can then be found.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/README.md leads each audience to its contents file, and the root README links to it first
- [ ] #2 docs/introduction.md and docs/glossary.md explain tada without knowledge of its code
- [ ] #3 All runbooks are in the contents file for administrators
- [ ] #4 A unit test fails for a relative link or anchor that leads nowhere, and for a file in docs/ that cannot be reached from docs/README.md
- [ ] #5 The section about CI is in docs/checks.md, and links to it follow
<!-- AC:END -->

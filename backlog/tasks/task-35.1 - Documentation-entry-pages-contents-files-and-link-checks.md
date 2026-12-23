---
id: TASK-35.1
title: 'Documentation: entry pages, contents files and link checks'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T20:49:07Z'
updated_date: '2026-12-23T21:06:23Z'
field_updated_at:
  content: '2026-12-23T21:06:23.208Z'
  status: '2026-12-23T21:06:23.208Z'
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
  - at: '2026-12-23T21:06:22Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-23T21:06:23Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The other parts need a frame to fill: one entry with a way for each audience, contents files in reading order over what exists, and checks that keep links and reachability right. Useful alone, because the existing documents can then be found.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/README.md leads each audience to its contents file, and the root README links to it first
- [x] #2 docs/introduction.md and docs/glossary.md explain tada without knowledge of its code
- [x] #3 All runbooks are in the contents file for administrators
- [x] #4 A unit test fails for a relative link or anchor that leads nowhere, and for a file in docs/ that cannot be reached from docs/README.md
- [x] #5 The section about CI is in docs/checks.md, and links to it follow
<!-- AC:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
docs/README.md leads users, administrators, developers and security reviewers to contents pages in reading order. docs/introduction.md and docs/glossary.md explain tada without its code. The section about CI moved to docs/checks.md. Tests in dev/docs fail for a link or an anchor that leads nowhere, a page that cannot be found, and a runbook without a place in the contents for administrators. The guides themselves follow in TASK-35.2 and TASK-35.3; until then the contents for users link to the development setup, and say so.
<!-- SECTION:FINAL_SUMMARY:END -->

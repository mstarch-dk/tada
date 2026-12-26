---
id: TASK-33.5
title: 'Limits on what may wait: runs, released items and changes for a reviewer'
status: To Do
assignee: []
created_date: '2026-12-26T11:02:30Z'
labels:
  - limits
  - security
dependencies: []
references:
  - docs/threat-model.md
parent_task_id: TASK-33
priority: low
type: feature
ordinal: 132000
workflow_history:
  - at: '2026-12-26T11:02:30Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threat T29. tada limits how many runs work at the same time and what they cost in a day, but not how many runs or released items may wait, nor how many changes wait for a reviewer. A flood costs no money, but buries what matters. The threat model names a test that does not exist yet: a hundred triggers start no more than the limit. At most ten open pull requests are already the limit for a repository that works without an approval.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 It is decided, with a reason for each, which waiting lists get a limit and what happens at it
- [ ] #2 A test with a hundred released items and a hundred started runs shows that no more than the limit work, and that a person can still start an urgent one
- [ ] #3 docs/limits lists the new limits
<!-- AC:END -->

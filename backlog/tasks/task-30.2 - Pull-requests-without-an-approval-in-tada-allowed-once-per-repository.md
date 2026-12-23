---
id: TASK-30.2
title: Pull requests without an approval in tada, allowed once per repository
status: To Do
assignee: []
created_date: '2026-12-22T21:07:51Z'
updated_date: '2026-12-23T20:38:54Z'
field_updated_at:
  content: '2026-12-23T20:38:54.631Z'
labels:
  - promotion
  - security
dependencies:
  - TASK-30.1
  - TASK-21.26
  - TASK-21.12
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - docs/threat-model.md
parent_task_id: TASK-30
priority: high
type: feature
ordinal: 87000
workflow_history:
  - at: '2026-12-22T21:07:52Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The approval in tada also protects against agent code in CI (T11) and against carrying something out through a public pull request (T26). ADR-0040 replaces it by conditions of the repository, which the owner confirms once. Without this permission every item is manual.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Only the owner allows auto and plan for a repository, and tada refuses while one of the three conditions of ADR-0040 is not met
- [ ] #2 Several pull requests per repository are open at once, at most ten, and then no new item begins
- [ ] #3 tada never merges, approves or switches on auto-merge, shown in a test and against the rules on a test repository
- [ ] #4 For a public repository, agents get only items that are marked as public
- [ ] #5 The repository of tada stays manual
- [ ] #6 Threat model, validator and promotion diagram are updated
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 21.12 [Dependency and licence gate] has to exist first, by decision of the owner: in auto its checks decide about a new package.
<!-- SECTION:NOTES:END -->

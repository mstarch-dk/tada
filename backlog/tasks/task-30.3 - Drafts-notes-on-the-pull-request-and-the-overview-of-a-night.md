---
id: TASK-30.3
title: Drafts, notes on the pull request and the overview of a night
status: To Do
assignee: []
created_date: '2026-12-22T21:07:52Z'
labels:
  - promotion
  - ui
dependencies:
  - TASK-30.2
  - TASK-21.23
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-30
priority: medium
type: feature
ordinal: 88000
workflow_history:
  - at: '2026-12-22T21:07:52Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
In auto, tada decides what it is unsure of and says so. The pull request then has to show in a minute what needs attention, and work that did not pass must be easy to use.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The pull request shows first the assumptions, changed tests, new packages, criteria not shown and findings of the reviewer
- [ ] #2 Text of agents appears there as plain text without links, images or HTML, marked, and after the secret scan
- [ ] #3 After the last try, a change that is safe to show becomes a draft that says what failed; a secret, a protected path or a refused type never reaches GitHub
- [ ] #4 Items that were too hard do not pause the repository, and an unusual cost ends only the run
- [ ] #5 tada status lists a night: ready, drafts, left with a reason, and the cost
<!-- AC:END -->

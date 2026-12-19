---
id: TASK-11
title: Record merges and reverts of promoted changes
status: To Do
assignee: []
created_date: '2026-12-19T20:11:00Z'
updated_date: '2026-12-19T20:42:00Z'
labels:
  - phase-1
milestone: m-1
dependencies:
  - TASK-12.12
references:
  - docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md
priority: medium
type: feature
ordinal: 40000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Success criterion 4 allows less than 5 % reverted within 30 days, and nothing measures that yet. ADR-0018 decided which signals count and that only certain links do. The record must start with the first promotion, because merges that nobody recorded cannot be linked later without manual work.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A merged promotion is recorded with its merge commits for a merge commit, a squash and a rebase
- [ ] #2 A revert is linked to the right promotion and its runs, for git revert and for the revert button of GitHub; a revert of a revert cancels the first
- [ ] #3 Caused-by: #<number> in a pull request counts only when its author has write access
- [ ] #4 A signal without a certain link is shown, but is not in the revert rate
- [ ] #5 The revert rate within 30 days is shown with the number of merges behind it, and leaves out changes whose 30 days are not over
- [ ] #6 Text of a signal reaches no agent, and a signal starts no run
- [ ] #7 It works without a public address of the platform
<!-- AC:END -->

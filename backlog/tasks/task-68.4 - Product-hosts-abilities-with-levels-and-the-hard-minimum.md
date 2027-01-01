---
id: TASK-68.4
title: 'Product hosts: abilities with levels, and the hard minimum'
status: To Do
assignee: []
created_date: '2027-01-01T17:50:52Z'
labels:
  - product-hosts
dependencies:
  - TASK-68.1
  - TASK-68.2
references:
  - docs/research/product-hosts.md
  - internal/language/capabilities.go
  - internal/promotion/look.go
  - internal/protection/github.go
parent_task_id: TASK-68
priority: medium
type: feature
ordinal: 191000
workflow_history:
  - at: '2027-01-01T17:50:57Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Today tada compares the rulesets of GitHub. For other hosts it has to ask for the goals behind them, such as that its own account cannot merge. Abilities have the form of those of languages, but with two halves: what the provider can do, and what the host enforces for this repository now. The second can change each day.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 tada promotes nothing to a repository where its account could merge, push to main or push tags, or where it cannot see that
- [ ] #2 Every other rule that is missing is shown to the owner, and the change then waits for an approval in tada, in each mode
- [ ] #3 A rule that is lifted after a repository was connected is noticed, and has the same effect
- [ ] #4 For GitHub, the same repositories may work without an approval as before
- [ ] #5 A made-up provider without an ability leads to a visible not checked or to a refusal, and never to green
<!-- AC:END -->

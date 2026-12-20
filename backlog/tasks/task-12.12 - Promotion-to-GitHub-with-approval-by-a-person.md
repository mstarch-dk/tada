---
id: TASK-12.12
title: Promotion to GitHub with approval by a person
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:52:00Z'
labels:
  - phase-1
  - promotion
  - security
milestone: m-1
dependencies:
  - TASK-12.10
  - TASK-12.11
  - TASK-9
references:
  - docs/adr/0010-forgejo-as-staging-layer-with-github-as-product.md
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 53000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
This is the step with an effect outside tada: after it, code is in the product. Threat T20 is that something else is merged than what was tested. tada has no GitHub App before phase 3, so it must also be decided which limited credential opens the pull request; ADR-0016 expects an author who cannot approve or change workflows.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 It is decided and recorded which GitHub credential phase 1 uses and what it can do; it is limited to market-radar, and tests show that it cannot merge, change a workflow or change the rules
- [ ] #2 Only a person with the role approver can approve, and the approval belongs to one tree hash
- [ ] #3 Changing the tree after the approval, also at the last moment, stops the promotion
- [ ] #4 The approver sees the diff, the gate results, the cost, what was not checked, and the effect in plain words with an example of before and after
- [ ] #5 A rejection stores its reason, and the work item goes to a person
- [ ] #6 The pull request opens on the stand-in for GitHub in the tests and on a test repository at GitHub
- [ ] #7 No branch of a private repository reaches GitHub before the approval
- [ ] #8 Only integrations holds the credential
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.4: refuse to promote a run that has model_calls with the provider fake or replay, or no model calls. Only a check here stops it.
<!-- SECTION:NOTES:END -->

---
id: TASK-21.39
title: Ask tada's reviewer about a finished change
status: To Do
assignee: []
created_date: '2026-12-29T16:39:35Z'
updated_date: '2026-12-29T18:01:03Z'
field_updated_at:
  content: '2026-12-29T18:01:03.496Z'
labels: []
dependencies:
  - TASK-21.38
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 161000
workflow_history:
  - at: '2026-12-29T16:39:37Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Part of the opt-in review that the owner decided on 2026-12-29 (TASK-21.24): when a change waits for a decision, a person can still ask tada's reviewer to look at it, from the page, with tada review --ask and through MCP. The reviewer is the agent of ADR-0037 in its own sandbox, for exactly the tree that waits. The run is over, so a finding that blocks does not send the change back: the person who approves needs a reason, or rejects it. A review costs up to 0.80 EUR and sends the code to the provider of the reviewer, so the data level must allow it. ADR-0038 lets an assistant start nothing today.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has decided whether an assistant may ask for a review by itself, and has accepted the change of ADR-0038
- [ ] #2 A person can ask for a review of a change that waits, on the page and on the command line, and sees the price first
- [ ] #3 A review counts only for the tree that it saw, and there are at most two for one tree
- [ ] #4 The data level and the family of the model are checked before anything is sent
- [ ] #5 The audit log says who asked, and whether it was an assistant
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-29: the owner wants to choose a review also after the work is done, so this belongs to the review policies of TASK-21.38 and comes directly after it.
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-29T16:39:53Z by @claude

> May your assistant ask tada's reviewer by itself, through MCP? Recommended: yes, for a change that already waits, at most two reviews for one tree, and within the daily limit on money. It can only add an opinion: it approves, changes and releases nothing. It does spend up to 0.80 EUR and send the code to Anthropic without your click. The other way: the assistant proposes it, and you confirm on the page.
<!-- SECTION:QUESTIONS:END -->

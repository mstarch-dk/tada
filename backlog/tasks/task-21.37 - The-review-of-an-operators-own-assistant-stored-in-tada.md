---
id: TASK-21.37
title: The review of an operator's own assistant, stored in tada
status: To Do
assignee: []
created_date: '2026-12-28T16:58:06Z'
updated_date: '2026-12-29T16:39:54Z'
field_updated_at:
  content: '2026-12-29T16:39:54.649Z'
labels: []
dependencies: []
references:
  - >-
    docs/adr/0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/assistants.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 155000
workflow_history:
  - at: '2026-12-28T16:58:06Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner wants an operator to be able to have a change reviewed by hand, through MCP, with an assistant on their own subscription, such as Claude Code (2026-12-28, TASK-21.24). Today the assistant can read a change with tada mcp, and its opinion stays in the conversation. tada itself keeps to ADR-0004: it holds no login of a subscription and starts nothing. Open: whether such a review is only advice, or can count in place of the reviewer of the pipeline. The assistant works outside the sandbox, tada cannot check its model or its family, and the data level does not limit it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has decided whether the review is advice or can count, and has accepted the changes to ADR-0037 and ADR-0038 that this needs
- [ ] #2 An operator can hand in the findings of their assistant for exactly one tree of a change; a later tree does not have them
- [ ] #3 The approver sees who handed it in, that an assistant wrote it, and that tada did not check its model
- [ ] #4 Findings are cleaned of secrets and shown as text of strangers, as those of the reviewer
- [ ] #5 An assistant can still approve, release and start nothing, and the threat model covers the new way in
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-29, the owner decided in TASK-21.24: the review in the general pipeline should be opt-in, applied through MCP and through the operator's own agent when desired, and not by Claude for every run. This widens the task: today the reviewer is a fixed part of the pipeline work (ADR-0037, ADR-0039, internal/promotion/required.go). Open for the owner: the new text of the ADRs, what replaces the reviewer where an existing test changes (ADR-0039, point 4, and ADR-0045), whether a pull request without an approval may go without a review, and whether a review that somebody asked for can block.
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-29T16:39:54Z by @claude

> Is the review of an operator's own assistant advice, or can it count? Recommended: advice. It stands on the page of the change with the name of the person and the assistant, blocks nothing, and does not count as a review that passed, because tada cannot check which model wrote it or what it read.
<!-- SECTION:QUESTIONS:END -->

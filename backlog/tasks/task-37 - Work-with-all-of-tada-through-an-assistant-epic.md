---
id: TASK-37
title: Work with all of tada through an assistant (epic)
status: Done
assignee: []
created_date: '2026-12-25T08:40:36Z'
updated_date: '2026-12-29T19:47:49Z'
field_updated_at:
  status: '2026-12-29T19:47:49.721Z'
  content: '2026-12-29T19:47:49.721Z'
labels:
  - assistants
  - mcp
  - epic
dependencies: []
references:
  - docs/assistants.md
  - docs/user-stories.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
priority: medium
type: feature
ordinal: 118000
workflow_history:
  - at: '2026-12-25T08:40:36Z'
    status: To Do
  - at: '2026-12-29T19:47:49Z'
    from: To Do
    status: Done
    checked: {ac: [1, 2]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
People can work with the backlog in a conversation: their own assistant, such as Claude Code, uses the tools of `tada mcp`. It knows nothing of runs, plans, changes, requests or releases, so the conversation stops where the work of tada begins. The owner asked on 2026-12-25 whether tada should have a chat, and decided: the conversation is the one with the assistant that a person already has, and tada gives it the tools. There is no chat on the pages of tada (note in ADR-0038).

The assistant reads and prepares; the person decides on the pages. The gateway for tools stays for runs only.

Not part of this, because it has its place: answers to questions of a run and the "go" are 21.15 [Clarification] and 30.4 [Modes], talking to a working agent on the pages is 21.18 [Live steering], and proposed criteria on the pages are 31.7 [Agent proposes criteria]. None of this comes before 12.21 [First real bug fix].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A person can ask their assistant what waits for them, follow a run, understand a change and prepare a release, without leaving the conversation until they decide
- [x] #2 An assistant has no action that it did not have before: releasing, starting, steering, approving and answering stay refused, shown by a test
<!-- AC:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
All three subtasks are done and merged on 2026-12-25: 37.1 [Read runs, plans, changes] (#128), 37.2 [Prepare a decision] (#129) and 37.3 [Ready-made conversations] (#130).

Evidence: AC 1: the four prompts were each tried with a real assistant in Claude Code on test data (notes of 37.3), and TestAssistantSaysWhatWaits and TestAssistantPreparesRelease cover the tools. AC 2: TestAssistantMay, TestAssistantIsRefused and TestMCPTools. The tests passed in the subtasks and were not run again to close the epic.

Not checked: clients other than Claude Code, read_gate by a real assistant, and a run that waits at a question and not at its plan. Left over: Claude Code drops what follows the first word of an argument without quotation marks; the prompts and the guide make that visible.
<!-- SECTION:FINAL_SUMMARY:END -->

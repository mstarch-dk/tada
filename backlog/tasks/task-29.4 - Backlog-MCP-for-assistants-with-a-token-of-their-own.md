---
id: TASK-29.4
title: 'Backlog: MCP for assistants, with a token of their own'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:39Z'
updated_date: '2026-12-22T21:08:21Z'
field_updated_at:
  content: '2026-12-22T21:08:21.393Z'
labels:
  - backlog
  - mcp
  - security
dependencies:
  - TASK-29.2
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-29
priority: high
type: feature
ordinal: 77000
workflow_history:
  - at: '2026-12-22T20:42:40Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A developer works on the product with an assistant such as Claude Code. It needs the backlog, but must not release work to tada or approve a change, because a hidden instruction in a text could mislead it. The session of the person allows all of that, so the assistant needs a token that does not.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A person who is logged in makes a token for an assistant and can end it; it has no more rights than the person and ends like a session
- [ ] #2 With this token, releasing, starting a run and approving are refused, on every way in, shown in a test
- [ ] #3 An MCP server offers reading, searching, creating, editing, linking, taking and notes, with the rules of the package
- [ ] #4 The history says by the assistant of whom a change was made
- [ ] #5 It is described how to keep the session of the person away from the assistant
- [ ] #6 The threat model covers a misled assistant and a hostile item
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22, ADR-0040: the thread of an item (plan, questions, answers) for the assistant comes with 30.4 [Modes].
<!-- SECTION:NOTES:END -->

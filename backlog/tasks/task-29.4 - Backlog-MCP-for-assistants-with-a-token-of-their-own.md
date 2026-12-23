---
id: TASK-29.4
title: 'Backlog: MCP for assistants, with a token of their own'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:39Z'
updated_date: '2026-12-23T10:36:18Z'
field_updated_at:
  status: '2026-12-23T10:25:52.557Z'
  assignee: '2026-12-23T10:25:52.557Z'
  content: '2026-12-23T10:36:18.973Z'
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
  - docs/assistants.md
parent_task_id: TASK-29
priority: high
type: feature
ordinal: 77000
workflow_history:
  - at: '2026-12-22T20:42:40Z'
    status: To Do
  - at: '2026-12-23T10:25:52Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. A table assistant_tokens apart from sessions, so that a server which does not know it refuses the token instead of taking it for a person. The token ends 12 hours after the login that made it, after 1 hour without use, or when its person ends it; roles are read each time.
2. auth.Caller knows its assistant. May refuses everything for an assistant except a short list of actions (see, change the backlog). So a new action, such as the release of 29.6, is refused by default. The backlog package derives its actor from the caller and keeps refusing what only a person decides.
3. AssistantService in a proto file of its own: make, list and end tokens, only with the session of a person.
4. `tada mcp`: an MCP server over standard input and output that calls BacklogService with the token. It has no rule of its own, and refuses to start with the session of a person. The token is read for each call, so a new one needs no restart.
5. `tada login --assistant` stores the token in place of a session; `tada assistant` makes, lists and ends tokens. One page in web/ for the same.
6. Tests: every RPC against an assistant; release, start and approval by header, by cookie, on the command line and by MCP; history.
7. Docs: how to keep the session of the person away, threat model T30 and T32, user stories, architecture, ADR note. Rule in dev/affected.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22, ADR-0040: the thread of an item (plan, questions, answers) for the assistant comes with 30.4 [Modes].

Token, refusal rule, tada mcp, page Assistants and docs/assistants.md are built. Decided on the way: the token counts from the login that made it (12 hours at most), a logout or new login does not end it, transcripts are refused, and the MCP server is a command and not an address of api, so that a new token each day needs no new settings.
<!-- SECTION:NOTES:END -->

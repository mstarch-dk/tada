---
id: TASK-29.4
title: 'Backlog: MCP for assistants, with a token of their own'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:39Z'
updated_date: '2026-12-23T11:01:38Z'
field_updated_at:
  status: '2026-12-23T10:50:07.615Z'
  assignee: '2026-12-23T10:25:52.557Z'
  content: '2026-12-23T11:01:38.820Z'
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
  - at: '2026-12-23T10:50:07Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A developer works on the product with an assistant such as Claude Code. It needs the backlog, but must not release work to tada or approve a change, because a hidden instruction in a text could mislead it. The session of the person allows all of that, so the assistant needs a token that does not.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A person who is logged in makes a token for an assistant and can end it; it has no more rights than the person and ends like a session
- [x] #2 With this token, releasing, starting a run and approving are refused, on every way in, shown in a test
- [x] #3 An MCP server offers reading, searching, creating, editing, linking, taking and notes, with the rules of the package
- [x] #4 The history says by the assistant of whom a change was made
- [x] #5 It is described how to keep the session of the person away from the assistant
- [x] #6 The threat model covers a misled assistant and a hostile item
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

2026-12-23, the owner changed 'ends like a session' in criterion 1 to a longer life ('make the 29.4 token expiry more lenient, unless the assistant login process is transparent and easy'; renewal is by hand, so it is not). A token now ends 30 days after it was made, after 7 days without use, or when its person ends it. The numbers are starting values in internal/auth/assistants.go, proposed by the session of TASK-29 and not by the owner. This replaces the 12 hours and 1 hour in the plan and the note above. Migration 00029 was already applied to the shared local stack, so 00030 removes logged_in_at instead of a change in place; nothing was reset.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
An assistant has a token of its own (table assistant_tokens, page Assistants, tada assistant). It may see and change the backlog as far as its person may; every other action is refused by default, so a later release call is closed to it too. tada mcp offers ten tools as a client of BacklogService, without rules of its own. The history names the assistant and its person. docs/assistants.md says how to keep the session of the person away; T30 and T32 are extended. Shown by TestAssistantMay, TestAssistantToken, TestAssistantTokenEnds, TestAssistantCannotApprove, TestAssistantWorks, TestAssistantIsRefused and TestTableOfRights; make check passed on d214e0b. Not checked: the page in a real browser, a real assistant such as Claude Code with the tools, and the built command against the running local stack (that stack ran the code of another branch, without the call that makes a token).
<!-- SECTION:FINAL_SUMMARY:END -->

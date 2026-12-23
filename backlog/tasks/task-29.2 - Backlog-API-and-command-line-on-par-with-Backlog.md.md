---
id: TASK-29.2
title: 'Backlog: API and command line on par with Backlog.md'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:38Z'
updated_date: '2026-12-23T08:14:45Z'
field_updated_at:
  status: '2026-12-23T08:06:29.978Z'
  assignee: '2026-12-23T07:05:49.847Z'
  content: '2026-12-23T08:14:45.658Z'
labels:
  - backlog
  - cli
dependencies:
  - TASK-29.1
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
modified_files:
  - Makefile
  - cmd/api/main.go
  - cmd/tada/agent-instructions.md
  - cmd/tada/item.go
  - cmd/tada/item_database_test.go
  - cmd/tada/item_output.go
  - cmd/tada/item_test.go
  - cmd/tada/main.go
  - cmd/tada/run.go
  - db/queries/backlog.sql
  - dev/affected/rules.go
  - dev/kind/forward.sh
  - docs/architecture/pipeline.md
  - docs/architecture/services.md
  - docs/dev-setup.md
  - docs/user-stories.md
  - internal/README.md
  - internal/auth/check.go
  - internal/backlog/README.md
  - internal/backlog/api.go
  - internal/backlog/api_test.go
  - internal/backlog/backlog.go
  - internal/backlog/database_test.go
  - internal/backlog/edit.go
  - internal/backlog/read.go
  - internal/gen/db/backlog.sql.go
  - internal/gen/proto/tada/v1/backlog.pb.go
  - internal/gen/proto/tada/v1/tadav1connect/backlog.connect.go
  - proto/tada/v1/backlog.proto
  - web/src/gen/tada/v1/backlog_pb.ts
parent_task_id: TASK-29
priority: high
type: feature
ordinal: 75000
workflow_history:
  - at: '2026-12-22T20:42:39Z'
    status: To Do
  - at: '2026-12-23T07:05:49Z'
    from: To Do
    status: In Progress
  - at: '2026-12-23T08:06:29Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
People and assistants work with the backlog all day, so it has to be as quick as Backlog.md, which they know. The table in ADR-0038 lists its functions. An assistant uses a backlog well only when the tool explains how, which is why the instructions are part of this.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The command line creates, views, edits, links, searches, filters, takes, asks, answers, comments, archives and restores items
- [x] #2 It shows what is ready, what is blocked and by what, and the steps by dependency
- [x] #3 Every command that reads has JSON output with a version
- [x] #4 A command prints instructions for assistants: how to find, create, do and finish work
- [x] #5 The roles of ADR-0019 hold as in the table of ADR-0038, shown in a test for each row
- [x] #6 tada item, start and run work as before
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/backlog: find a repository by its staging or product name, change several items in one transaction, and name the open blockers of each item. No migration.
2. proto/tada/v1/backlog.proto with BacklogService, and backlog.API in the service api: items, flow, history, milestones, requests, settings. The actor comes from one place, where 29.4 [MCP for assistants] adds the assistant. No RPC for a release: that is 29.6 [Release and start by itself].
3. cmd/tada: tada item list, search, flow, view, history, create, edit, take, ask, answer, comment, archive, restore, promote, demote, delete, settings; tada milestone; tada request; tada agent-instructions. --json with schemaVersion and kind on every reading command. The repository comes from --repo, TADA_REPOSITORY or the git remote.
4. tada item <owner/name> <file>, start and run stay as they are.
5. Tests: the table of rights of ADR-0038 row by row through the API, and every command against a real Postgres and handler, in make backlog-test. The commands in the instructions are checked against the real flags.
6. Docs: README of the package, dev-setup, services and pipeline diagrams, user stories.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Details that were left open, and what was chosen:

- The repository comes from --repo, TADA_REPOSITORY or the remote origin, and can have its name on staging or on GitHub.
- "Every command that reads" means those of the backlog. tada status, show and review have no JSON.
- A command reads the version right before it writes. --version names an older one, for replacing a long text.
- An edit of several items changes all or none, at most 100.
- A filter with a value that does not exist is refused, because an empty list would look like an answer.
- AnswerRequest and WithdrawAnswer exist in the API for the pages, and the command line has no command for them (ADR-0038: people answer on the pages). Until a page exists, a person can let an item stop waiting.
- There is no RPC for a release: 29.6 [Release and start by itself]. The actor comes from one field of backlog.API, where 29.4 [MCP for assistants] adds the assistant.
- Agents are refused in the rows Read and Add notes of the table until 29.7 [Agents read the backlog] and 29.8 [Closing notes].

Found on the way: kind-e2e failed twice in TestFlow. A connection that Temporal refuses can end kubectl port-forward, and TestTemporalNeedsACertificate makes such connections. dev/kind/forward.sh now opens the forward again on the same port.

backlog-test failed once with a deadlock in TestImportedItem: since 29.3 [Trial import] two packages add the same imported names to the table actors at the same time, in another order. The test now adds them first. For 29.11 [Move of the backlog]: two real imports at once, with names that are new to tada, could meet the same deadlock; Postgres then ends one of them, and nothing is half written.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
People and their assistants can use the shared backlog on the command line, through BacklogService in api. The rules stay in internal/backlog; no migration was needed.

Evidence for the criteria:
1. TestEveryCommand in cmd/tada/item_database_test.go, with the handlers of api, real sessions and Postgres
2. The same test (list --ready, --blocked, flow), and TestReadyAndFlow
3. The same test reads every such command with --json; TestJSON
4. tada agent-instructions; TestInstructionsWork runs every command that it shows
5. TestTableOfRights in internal/backlog/api_test.go
6. TestOldCommands, and TestFlow in dev-e2e and kind-e2e with tada run

The results of make check are in the pull request.

To know: an assistant uses the session of its person until 29.4 [MCP for assistants], so only the instructions keep it from starting a run or approving. Requests can be raised but not answered until a page exists.
<!-- SECTION:FINAL_SUMMARY:END -->

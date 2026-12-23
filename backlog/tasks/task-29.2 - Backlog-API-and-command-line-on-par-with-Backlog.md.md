---
id: TASK-29.2
title: 'Backlog: API and command line on par with Backlog.md'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:38Z'
updated_date: '2026-12-23T07:05:49Z'
field_updated_at:
  status: '2026-12-23T07:05:49.847Z'
  assignee: '2026-12-23T07:05:49.847Z'
  content: '2026-12-23T07:05:49.847Z'
labels:
  - backlog
  - cli
dependencies:
  - TASK-29.1
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
People and assistants work with the backlog all day, so it has to be as quick as Backlog.md, which they know. The table in ADR-0038 lists its functions. An assistant uses a backlog well only when the tool explains how, which is why the instructions are part of this.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The command line creates, views, edits, links, searches, filters, takes, asks, answers, comments, archives and restores items
- [ ] #2 It shows what is ready, what is blocked and by what, and the steps by dependency
- [ ] #3 Every command that reads has JSON output with a version
- [ ] #4 A command prints instructions for assistants: how to find, create, do and finish work
- [ ] #5 The roles of ADR-0019 hold as in the table of ADR-0038, shown in a test for each row
- [ ] #6 tada item, start and run work as before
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

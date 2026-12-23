---
id: TASK-29.3
title: 'Backlog: trial run of the import from Backlog.md'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:39Z'
updated_date: '2026-12-23T07:06:38Z'
field_updated_at:
  status: '2026-12-23T07:06:38.974Z'
  assignee: '2026-12-23T07:06:38.974Z'
  content: '2026-12-23T07:06:38.974Z'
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
ordinal: 76000
workflow_history:
  - at: '2026-12-22T20:42:39Z'
    status: To Do
  - at: '2026-12-23T07:06:38Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The backlog of tada is the test of the model: 104 tasks with dependencies, history and long notes. A trial run early shows what the model lacks while it is still cheap to change.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A command reads a project through the JSON of Backlog.md, writes nothing, and names every value that has no place
- [ ] #2 An unknown version or field of the JSON stops it with a clear message
- [ ] #3 A run on the backlog of tada names no loss, or each loss has a task or a decision of the owner
- [ ] #4 A small fixture project with every field is imported into a throwaway database, and numbers, relations, texts, dates and history are compared
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Package internal/backlogimport. Read runs Backlog.md and reads its JSON strictly: another version, an unknown or missing field stops it. Lists of open, completed and archived tasks, drafts, milestones, documents and decisions, then task view of each task.
2. Map gives the items as tada would store them, and names every value without a place: unknown states, types and priorities, too long texts, links to nothing, circles, drafts and milestones whose texts the JSON lacks.
3. Write puts a mapped project into a database, in a transaction of the caller. Only tests call it until 29.11 [Export and move]. Its queries are in a file of their own; no migration unless the comparison shows a need.
4. Command: tada backlog import --trial <directory>. It asks no server and ends with an error if something has no place.
5. A fixture project of Backlog.md with every field, and its recorded JSON. Unit tests for refusals and losses. make backlog-import-test imports it into a throwaway Postgres, builds the JSON of Backlog.md from what is stored, and compares. The same test can take a real project.
6. Trial run on the backlog of tada, reading only. Losses that need the owner become questions here.
7. Docs, a rule in dev/affected, make check, pull request.
<!-- SECTION:PLAN:END -->

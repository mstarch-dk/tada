---
id: TASK-29.11
title: 'Backlog: export, and move of the backlog of tada'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:43Z'
labels:
  - backlog
  - cli
dependencies:
  - TASK-29.3
  - TASK-29.4
  - TASK-29.5
  - TASK-29.9
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: low
type: feature
ordinal: 84000
workflow_history:
  - at: '2026-12-22T20:42:44Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
This proves the epic. The export is also the way back and the copy to read when the server is down. It is open whether Backlog.md can take everything back, such as the history. The move changes how all work on tada is done, so the owner decides when, after some time of real use on market-radar.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 An export writes files that Backlog.md reads, started only by a person
- [ ] #2 Import, export and import again give the same JSON; every difference is listed and accepted by the owner
- [ ] #3 A second import changes nothing, and stops at an item that was changed in tada since
- [ ] #4 After the yes of the owner, the backlog of tada is moved, and the old files are marked as only for reading
- [ ] #5 CLAUDE.md, the README and the skill summarize-backlog use the new backlog
<!-- AC:END -->

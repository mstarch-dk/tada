---
id: TASK-29.11
title: 'Backlog: export, and move of the backlog of tada'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:43Z'
updated_date: '2026-12-23T11:49:19Z'
field_updated_at:
  status: '2026-12-23T11:49:19.096Z'
  assignee: '2026-12-23T11:49:19.096Z'
  content: '2026-12-23T11:49:19.096Z'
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
  - at: '2026-12-23T11:49:19Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Only criteria 1 to 3. The move (4 and 5) waits for the yes of the owner.

1. Try out how Backlog.md 2.0.5 reads its files, also hostile ones: sections, checklists, comments, questions, front matter, file names.
2. Export in internal/backlogimport: the stored backlog as a project of Backlog.md, and that as files. File names only from the number and safe characters of the title. A line that Backlog.md would read as a marker is changed so that it stays text, and is named.
3. A service of its own (new proto file) with ExportBacklog and ImportBacklog, handled in internal/backlogimport. Two new actions, closed to assistants: export for operators, import for admins, because it sets numbers, dates and names. Both leave an entry in the audit log.
4. The import runs in one transaction. What has no place must be accepted by its count. A second import compares: the same project changes nothing; an item that was changed or deleted in tada, or that is different or new in Backlog.md, stops it, and all of them are named.
5. Commands: tada backlog export <repository> <new directory>, which writes only below that directory, and tada backlog import without --trial.
6. Tests: refusal of an assistant and a run, second import, hostile texts read by the real Backlog.md, and the round trip of the fixture and of a real project (BACKLOG_PROJECT) in make backlog-test.
7. Round trip of the backlog of tada from one commit, list of differences in the README, and the question to the owner.
8. Documents, make check once, pull request.
<!-- SECTION:PLAN:END -->

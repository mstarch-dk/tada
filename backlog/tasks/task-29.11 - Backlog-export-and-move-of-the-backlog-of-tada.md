---
id: TASK-29.11
title: 'Backlog: export, and move of the backlog of tada'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:43Z'
updated_date: '2026-12-24T13:43:12Z'
field_updated_at:
  status: '2026-12-23T11:49:19.096Z'
  assignee: '2026-12-23T11:49:19.096Z'
  content: '2026-12-24T13:43:12.972Z'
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
modified_files:
  - cmd/api/main.go
  - cmd/api/main_test.go
  - cmd/tada/import.go
  - cmd/tada/import_database_test.go
  - cmd/tada/item_database_test.go
  - cmd/tada/main.go
  - db/queries/backlog_import.sql
  - dev/affected/rules.go
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/architecture/services.md
  - docs/assistants.md
  - docs/dev-setup.md
  - docs/threat-model.md
  - docs/user-stories.md
  - internal/README.md
  - internal/auth/auth_test.go
  - internal/auth/check.go
  - internal/auth/roles.go
  - internal/backlog/README.md
  - internal/backlog/read.go
  - internal/backlog/whole.go
  - internal/backlogimport/README.md
  - internal/backlogimport/api.go
  - internal/backlogimport/database_test.go
  - internal/backlogimport/export.go
  - internal/backlogimport/files.go
  - internal/backlogimport/files_test.go
  - internal/backlogimport/import.go
  - internal/backlogimport/import_test.go
  - internal/backlogimport/map.go
  - internal/backlogimport/save.go
  - internal/backlogimport/write.go
  - proto/tada/v1/backlog_files.proto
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
  - at: '2026-12-23T12:20:49Z'
    checked: {ac: [1, 2, 3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
This proves the epic. The export is also the way back and the copy to read when the server is down. It is open whether Backlog.md can take everything back, such as the history. The move changes how all work on tada is done, so the owner decides when, after some time of real use on market-radar.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 An export writes files that Backlog.md reads, started only by a person
- [x] #2 Import, export and import again give the same JSON; every difference is listed and accepted by the owner
- [x] #3 A second import changes nothing, and stops at an item that was changed in tada since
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Criteria 1 to 3 are done on 7fad195. **Waiting for the yes of the owner:** criterion 4, the move (import into the real tada, copy the three descriptions of the milestones by hand, mark the old files as only for reading), and criterion 5 (CLAUDE.md, README, skill summarize-backlog).

- **1, export:** `tada backlog export [--repo] <new directory>`. The real Backlog.md 2.0.5 reads the files (TestExportOfTada, TestBacklogFilesOut). An assistant's token and a run are refused (TestRightsOfFiles). About 90 hostile texts in every field change no other field, and no file is written outside the directory (TestHostileTexts, TestSave).
- **2, round trip:** the backlog of tada at commit 2c9c4e9, in a throwaway database: 132 tasks and 3 milestones have the same JSON of `task view`, and no field differs (TestRoundTrip with BACKLOG_PROJECT). The differences outside that JSON are in internal/backlogimport/README.md, accepted in question 1.
- **3, second import:** changes nothing, and stops at an item that was changed in tada since, with nothing written (TestSecondImport).
- **Checks:** `make check` passed on 7fad195, with web-test, auth-test, backlog-test, dev-e2e and kind-e2e.
- **Different from the plan:** the commands take the repository as `--repo`, not as an argument.

2026-12-24, decided by the owner: **Backlog.md stays authoritative for now,** because of backups, possible rework and the like. The backlog of tada is in tada only as a test copy. So criteria 4 and 5 stay open: the old files are not marked as only for reading, and CLAUDE.md, the README and the skill summarize-backlog keep using Backlog.md.

**The test copy** is in the local stack, repository mstarch-dk/tada, from commit 0916093: 151 items and 3 milestones, nothing released, no settings for an automatic start, no runs. The three descriptions of the milestones were copied by hand. It does not follow Backlog.md, and work is not recorded there. A second import changed nothing. The export, read by Backlog.md, gave the same JSON of task view for all 151 tasks. TestRoundTrip, TestImport, TestSecondImport and TestReleasedIsTheOnlyWay passed on the same commit.

**For the real move:** the yes of the owner, a decision on backups, and an installation with the backlog; the pilot was last updated before it was built (4575d6a). Import again from Backlog.md then, into a repository without the test copy, because a second import stops when anything differs.

2026-12-24: the pilot now runs d4688b1, so its database has the tables of the backlog. The tools of the backlog and the pages are not there; that is TASK-21.31 [Phase 2 on the pilot].
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-23T12:20:40Z

> Are these differences after import and export accepted for the backlog of tada: descriptions of milestones are not imported, field_updated_at is gone, and config.yml is written new?

Answered 2026-12-23T12:20:41Z

> Yes, accepted by the owner on 2026-12-23. This does not move the backlog. The three descriptions of the milestones are copied by hand at the move.
<!-- SECTION:QUESTIONS:END -->

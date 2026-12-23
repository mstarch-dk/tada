---
id: TASK-29.3
title: 'Backlog: trial run of the import from Backlog.md'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:39Z'
updated_date: '2026-12-23T07:39:41Z'
field_updated_at:
  status: '2026-12-23T07:39:41.685Z'
  assignee: '2026-12-23T07:06:38.974Z'
  content: '2026-12-23T07:39:41.686Z'
labels:
  - backlog
  - cli
dependencies:
  - TASK-29.1
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
  - internal/backlogimport/README.md
modified_files:
  - Makefile
  - cmd/tada/import.go
  - cmd/tada/main.go
  - db/queries/backlog_import.sql
  - dev/affected/rules.go
  - internal/README.md
  - internal/backlog/README.md
  - internal/backlogimport/README.md
  - internal/backlogimport/database_test.go
  - internal/backlogimport/import_test.go
  - internal/backlogimport/map.go
  - internal/backlogimport/read.go
  - internal/backlogimport/testdata/answers.json
  - internal/backlogimport/write.go
  - internal/gen/db/backlog_import.sql.go
  - internal/backlogimport/testdata/project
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
  - at: '2026-12-23T07:15:15Z'
    checked: {ac: [1, 2, 4]}
  - at: '2026-12-23T07:39:41Z'
    from: In Progress
    status: Done
    checked: {ac: [3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The backlog of tada is the test of the model: 104 tasks with dependencies, history and long notes. A trial run early shows what the model lacks while it is still cheap to change.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A command reads a project through the JSON of Backlog.md, writes nothing, and names every value that has no place
- [x] #2 An unknown version or field of the JSON stops it with a clear message
- [x] #3 A run on the backlog of tada names no loss, or each loss has a task or a decision of the owner
- [x] #4 A small fixture project with every field is imported into a throwaway database, and numbers, relations, texts, dates and history are compared
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Package internal/backlogimport. Read runs Backlog.md and reads its JSON strictly: another version, an unknown or missing field stops it. Lists of open, completed and archived tasks, drafts, milestones, documents and decisions, then task view of each task.
2. Map gives the items as tada would store them, and names every value without a place: unknown states, types and priorities, too long texts, links to nothing, circles, drafts and milestones whose texts the JSON lacks.
3. Write puts a mapped project into a database, in a transaction of the caller. Only tests call it until 29.11 [Export and move]. Its queries are in a file of their own; no migration unless the comparison shows a need.
4. Command: tada backlog import --trial <directory>. It asks no server and ends with an error if something has no place.
5. A fixture project of Backlog.md with every field, and its recorded JSON. Unit tests for refusals and losses. make backlog-test imports it into a throwaway Postgres, builds the JSON of Backlog.md from what is stored, and compares. The same test can take a real project.
6. Trial run on the backlog of tada, reading only. Losses that need the owner become questions here.
7. Docs, a rule in dev/affected, make check, pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
**Result on tada's own backlog** (main at 73fdf51, 2026-12-23, Backlog.md 2.0.5): 124 items (75 done, 11 in progress, 38 ready), 3 milestones, 94 parents, 210 dependencies, 246 labels, 671 criteria, 1 question, 2 comments, 249 entries of the history, 225 links and 304 changed files. The trial run names one kind of loss: the descriptions of the three milestones, see the question.

**Evidence**

1. `tada backlog import --trial <directory>` in cmd/tada/import.go. It uses no server and no database. TestMap and TestLosses in internal/backlogimport: each changes one value and expects that it is named.
2. TestUnknownJSON: other version, unknown, missing or differently spelled field, also in calculated parts and lists. It also worked for real: the first run on tada stopped at a task whose `path` was missing, because it came from another branch.
3. The descriptions of the three milestones are the only loss, and the owner decided to copy them by hand, see the question. Nothing else is lost: all 124 tasks were imported into a throwaway Postgres, the JSON of Backlog.md was written from what was stored, and it was the same for each, also ready and blocked. A line-by-line comparison of the task files with the JSON found no text missing (2182 lines, of which 12 are only markup).
4. TestImport in internal/backlogimport/database_test.go, with testdata/project. `make backlog-test`.

**Found, for 29.11 [Export and move]**

- Backlog.md mixes in tasks and states of other branches and worktrees, also uncommitted ones. The move should read one commit, unpacked outside git. The README of internal/backlogimport shows how.
- **Copy the descriptions of the three milestones by hand** (decision of the owner).
- The JSON lacks the description of a milestone, the texts of a draft and the defaults of the definition of done. tada has no drafts and no defaults today.
- An export will differ in the order of assignees and dependencies, and in the time of the last change of a task that was never changed. These need the owner's acceptance in the epic's criteria.
- `Write` is there, and only tests use it. Still missing: who may import, the audit entry, and a second import that changes nothing and stops at an item that was changed in tada. Today a second import is refused as a whole.

**Decided here**

- A finished task stays done, although Backlog.md calls it archived after a clean-up. ADR-0038 maps archived to declined; that would block everything that waits for it. An unfinished archived task becomes declined, with its last status in the reason.
- Names stay text, also when a person in tada has the same one: a name in a file proves nothing.
- The link from a question to the decision that it became has no place. tada uses none, so the schema stays as it is. No migration was needed, and 00026 is free.
- The label for-person becomes the mark.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
`tada backlog import --trial <directory>` reads a project through the JSON of Backlog.md, writes nothing, and names every value that has no place in the shared backlog. Another version, or an unknown or missing field, stops it. The package is internal/backlogimport; its README has the mapping and the differences.

All 124 tasks of tada fit: they were imported into a throwaway Postgres, and the JSON of Backlog.md written back from it was the same. The only loss is the description of the three milestones, which the owner decided to copy by hand in 29.11 [Export and move].

Evidence: TestUnknownJSON, TestMap, TestLosses, TestImport and TestLimits. make check passed on 18a2cac with backlog-test and dev-e2e.

To know: a finished task stays done, although Backlog.md calls it archived after a clean-up. The real import and the export are 29.11.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-23T07:15:07Z by @claude

> The JSON of Backlog.md has no description of a milestone, and all three milestones of tada have one. How do they get into tada? Recommended: copy the three texts by hand in the move (29.11 [Export and move]), which leaves ADR-0038 as it is. Otherwise the import also reads the files of the milestones, an exception to 'the JSON and not the files' in ADR-0038. Or they are given up: each is one paragraph about its phase, which plan v3 section 16 has too.

Answered 2026-12-23T07:39:41Z by @mstarch

> Copy by hand, decided by the owner on 2026-12-23. The three texts are pasted into tada once, in the move (29.11 [Export and move]). ADR-0038 stays as it is, and the import does not read the files of milestones.
<!-- SECTION:QUESTIONS:END -->

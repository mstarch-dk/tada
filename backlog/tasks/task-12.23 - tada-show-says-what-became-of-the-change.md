---
id: TASK-12.23
title: tada show says what became of the change
status: Done
assignee:
  - '@claude'
created_date: '2026-12-26T15:22:16Z'
updated_date: '2026-12-26T16:15:27Z'
field_updated_at:
  content: '2026-12-26T16:15:27.602Z'
  status: '2026-12-26T16:15:27.602Z'
labels:
  - pilot
dependencies: []
references:
  - cmd/tada/show.go
  - internal/bugfix/api.go
modified_files:
  - cmd/tada/mcp.go
  - cmd/tada/output_test.go
  - cmd/tada/show.go
  - db/queries/runs.sql
  - dev/affected/rules.go
  - docs/guide/commands.md
  - internal/bugfix/api.go
  - internal/gen/db/runs.sql.go
  - internal/gen/proto/tada/v1/run.pb.go
  - proto/tada/v1/run.proto
  - web/src/gen/tada/v1/run_pb.ts
  - cmd/tada/show_database_test.go
parent_task_id: TASK-12
priority: medium
type: bug
ordinal: 135000
workflow_history:
  - at: '2026-12-26T15:22:16Z'
    status: In Progress
  - at: '2026-12-26T16:15:27Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Seen on 2026-12-26 in TASK-12.22 [Rehearsal on the pilot]: after the change of run 01a2b2a7-0342-7c60-a56e-b7d84a3f53f2 was approved, became a pull request and was merged on GitHub, `tada show` still said "No person has approved it yet" and "An approver decides now". The stored promotion was right. The command knows only that the run succeeded: GetRun does not say what became of the change, while ListRuns does. `tada follow` prints the same text at its end. A person who reads it could look for a decision that was made long ago.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 `tada show` says whether the change waits for a decision, was approved, has an open pull request, was merged, rejected or withdrawn, or has a pull request that was closed
- [x] #2 It asks for a decision only while nobody has decided
- [x] #3 `tada follow` says the same at the end of a run
- [x] #4 A test on the stored states and a test of the text fail without the fix
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. GetRun answers what became of the change, the number of the pull request and why the change was withdrawn, with the same rules as ListRuns.
2. printRun, which show and follow share, turns that into text. With an older server, which does not say it, it points to tada review.
3. Tests of the text and on Postgres, and docs/guide/commands.md.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
GetRun has the fields change, pull_request_number and withdrawn_reason now, with the rules of ListRuns. tada show and tada follow share printRun, so both are corrected. A server older than the command does not send the state, and the command says so. TestShowSaysWhatBecameOfTheChange and TestPrintRun pass, and fail with the old show.go. backlog-test is required now when cmd/tada/show*.go changes.

All checks of make check passed on 86d7bfd: the quick ones, web-test, backlog-test, dev-e2e and bugfix-test. kill-test was only recommended because of db/queries/runs.sql and was left out: the new query only reads, for GetRun.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada show and tada follow say what became of the change of a run: it waits for a decision, was approved, has a pull request that is open, merged or closed, or was rejected or withdrawn. They ask for a decision only while nobody has decided. GetRun sends that state now, by the rules of ListRuns. Tests of the text and on Postgres fail without the fix. The pilot shows it after its next update.
<!-- SECTION:FINAL_SUMMARY:END -->

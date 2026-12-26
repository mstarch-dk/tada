---
id: TASK-50.5
title: 'Go code quality: stricter lint'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-26T17:52:40Z'
updated_date: '2026-12-26T19:18:28Z'
field_updated_at:
  status: '2026-12-26T19:18:28.812Z'
  assignee: '2026-12-26T18:53:52.883Z'
  content: '2026-12-26T19:18:28.812Z'
labels:
  - go
dependencies:
  - TASK-50.4
parent_task_id: TASK-50
priority: low
type: chore
ordinal: 141000
workflow_history:
  - at: '2026-12-26T17:52:41Z'
    status: To Do
  - at: '2026-12-26T18:53:52Z'
    from: To Do
    status: In Progress
    checked: {ac: [1, 2]}
  - at: '2026-12-26T19:18:28Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Only the default linters run. 59 nolint comments name gosec, which is not enabled.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 errorlint, nilerr, unparam, sqlclosecheck, rowserrcheck, modernize, noctx, gosec and gocognit run in make lint, without noisy rules
- [x] #2 make lint passes
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
All nine linters of criterion 1 run, and nolintlint, which refuses a nolint that is not needed. Left out in .golangci.yml, with the reason: the rules of gosec on commands and files; gosec, noctx and unparam in tests; noctx in dev/. Four functions are above the limit of 60 and have a nolint: printChange (87), compareLanguage (101), pyScope.read (86), pythonReader.line (84). Four build tags were missing, so the tests behind auditlog, bugfix, definitions and recordeddata were never linted. No bug was found.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Merged as pull request 167. The slow suites are owed to the consolidated test of TASK-50.
<!-- SECTION:FINAL_SUMMARY:END -->

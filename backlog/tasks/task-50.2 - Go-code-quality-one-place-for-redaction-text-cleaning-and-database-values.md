---
id: TASK-50.2
title: 'Go code quality: one place for redaction, text cleaning and database values'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-26T17:52:36Z'
updated_date: '2026-12-26T18:35:57Z'
field_updated_at:
  status: '2026-12-26T18:35:57.647Z'
  assignee: '2026-12-26T18:08:42.687Z'
  content: '2026-12-26T18:35:57.647Z'
labels:
  - go
dependencies:
  - TASK-50.1
parent_task_id: TASK-50
priority: medium
type: chore
ordinal: 138000
workflow_history:
  - at: '2026-12-26T17:52:37Z'
    status: To Do
  - at: '2026-12-26T18:08:42Z'
    from: To Do
    status: In Progress
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-26T18:35:57Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Small helpers exist up to 13 times, and the copies that clean or shorten a text have different rules. Packages import modelgateway only to redact secrets.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 backlog, gates, promotion and mcpgateway do not import modelgateway for redaction
- [x] #2 pgUUID, the cleaning of a text for Postgres and the answer to an internal error exist once each
- [x] #3 Variants of shorten that differ on purpose stay, and say why
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
New packages: internal/redact (moved from modelgateway, with its tests), internal/pg (UUID, MaybeUUID, Text, Clean) and internal/rpc (Internal). untrusted.Shorten replaces six copies. Kept on purpose, each with a comment: evals keeps the end of a text, gates.cut counts bytes, modelgateway and mcpgateway write ? for a bad character. One difference: rpc.Internal passes on an error that is for the client already, which overview, control, tools, scoreboard and the findings of a review hid before. By reading, none of them gets such an error there.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Merged as pull request 165. internal/redact, internal/pg and internal/rpc have the helpers once. The slow suites are owed to the consolidated test of TASK-50.
<!-- SECTION:FINAL_SUMMARY:END -->

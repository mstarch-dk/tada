---
id: TASK-50.1
title: 'Go code quality: one package starts and stops the services'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-26T17:52:36Z'
updated_date: '2026-12-26T17:55:16Z'
field_updated_at:
  status: '2026-12-26T17:52:42.280Z'
  assignee: '2026-12-26T17:52:42.280Z'
  content: '2026-12-26T17:55:16.795Z'
labels:
  - go
dependencies: []
modified_files:
  - cmd/api/main.go
  - cmd/audit-copier/main.go
  - cmd/backlog-tools/main.go
  - cmd/integrations/main.go
  - cmd/mcp-gateway/main.go
  - cmd/model-gateway/main.go
  - cmd/orchestrator-worker/main.go
  - cmd/tada/eval.go
  - docs/limits/limits.yaml
  - internal/README.md
  - internal/service/service.go
parent_task_id: TASK-50
priority: medium
type: bug
ordinal: 137000
workflow_history:
  - at: '2026-12-26T17:52:36Z'
    status: To Do
  - at: '2026-12-26T17:52:42Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
cmd/api ends as soon as its shutdown begins, so a restart can cut off requests that are under way. The other HTTP services have the same copied code with the missing wait. Required variables and the S3 client are copied too.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A request that is under way when a service is told to stop gets its answer, and a test shows it
- [ ] #2 api, model-gateway, mcp-gateway and backlog-tools serve through the same function, each with its own time to stop
- [ ] #3 Services and tools make the S3 client in one place
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Test: a slow request survives the stop; see it fail with the code of cmd/api
2. internal/service with Env, Serve and Objects
3. Use it in the services, and in audit-copier and tada eval where it fits
4. internal/README.md and dev/affected/rules.go
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
The new test failed with the old code of cmd/api and passes now. On the pilot, Docker kills api, mcp-gateway and backlog-tools 10 seconds after it told them to stop, because compose.yaml sets a stop_grace_period only for model-gateway. The 20 seconds of the last two do not apply there. Not changed here.
<!-- SECTION:NOTES:END -->

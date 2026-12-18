---
id: TASK-1.7
title: Compose core profile and make targets
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - env
  - compose
milestone: m-0
dependencies:
  - TASK-1.1
  - TASK-1.5
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: feature
ordinal: 8000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The inner loop must run the whole platform on one machine without cloud accounts. The core profile provides the dependencies every service needs, including a second Forgejo that stands in for GitHub as the product layer.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Profile core starts: Postgres with pgvector (databases tada, temporal and forgejo created at init), Temporal with its UI, two Forgejo instances (staging and github-standin on distinct ports), and MinIO with the buckets needed by the plan
- [ ] #2 All images are pinned to explicit tags (no latest) and every service has a healthcheck
- [ ] #3 make dev-up brings the stack healthy in under 2 minutes cold and under 20 seconds warm on this machine; measured times are recorded
- [ ] #4 make dev-down, dev-reset (asks for confirmation, removes volumes) and dev-logs work; data survives dev-down followed by dev-up
- [ ] #5 The Temporal default namespace exists and the Temporal UI is reachable
- [ ] #6 Ports and measured memory use of the stack are documented
<!-- AC:END -->

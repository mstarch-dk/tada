---
id: TASK-1.22
title: 'ADR: release, deploy and incident scope'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - adr
  - scope
milestone: m-0
dependencies:
  - TASK-1.2
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 23000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The plan stops at the merged product PR by default, but revert and rework metrics need production signals linked back to runs. Leaving the boundary implicit would make phase 4 metrics unbuildable or scope-creep into deployment.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The ADR states where tada responsibility ends (default: merged product PR) or the alternative chosen
- [ ] #2 It lists the production signals to ingest (reverts, incident labels, alert webhooks) and how each is linked to the originating run
- [ ] #3 It states what is deferred to phase 6 (release and incident pipelines)
- [ ] #4 Status is Accepted with the owner as decider
<!-- AC:END -->

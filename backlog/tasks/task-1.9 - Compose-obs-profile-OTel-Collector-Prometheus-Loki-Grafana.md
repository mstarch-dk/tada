---
id: TASK-1.9
title: 'Compose obs profile: OTel Collector, Prometheus, Loki, Grafana'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - env
  - compose
  - observability
milestone: m-0
dependencies:
  - TASK-1.7
parent_task_id: TASK-1
priority: low
type: feature
ordinal: 10000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Telemetry is a core part of the product (cost per merged PR, traces per run), so the pipeline for it should exist in the inner loop before services start emitting. Kept optional to protect the memory budget.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Profile obs adds an OTel Collector (OTLP gRPC and HTTP), Prometheus, Loki and Grafana with provisioned datasources
- [ ] #2 A smoke script emits one trace, one metric and one log line through the collector and each can be found in Grafana
- [ ] #3 Core plus obs runs within the 12 GB budget; measured memory is recorded
- [ ] #4 The profile is off by default
<!-- AC:END -->

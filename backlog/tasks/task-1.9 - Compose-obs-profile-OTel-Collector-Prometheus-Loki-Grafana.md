---
id: TASK-1.9
title: 'Compose obs profile: OTel Collector, Prometheus, Loki, Grafana'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T09:46:00Z'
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
- [x] #1 Profile obs adds an OTel Collector (OTLP gRPC and HTTP), Prometheus, Loki and Grafana with provisioned datasources
- [x] #2 A smoke script emits one trace, one metric and one log line through the collector and each can be found in Grafana
- [x] #3 Core plus obs runs within the 12 GB budget; measured memory is recorded
- [x] #4 The profile is off by default
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Trace store: criterion 2 needs traces in Grafana, plan v3 has no Tempo. Martin chose (2026-12-18) to add Tempo to the local obs profile; add a dated note to plan v3.
2. Compose profile obs: OTel Collector (OTLP gRPC 4317, HTTP 4318) exporting traces to Tempo, metrics to Prometheus and logs to Loki; Grafana on 3002 with provisioned datasources. Ports from dev/doctor/ports.go, pinned tags, healthchecks, volumes.
3. make dev-obs-up starts core plus obs; make dev-up stays core only. make dev-obs-smoke sends one trace, metric and log through the collector and finds each through Grafana's datasource proxy.
4. Measure memory of core plus obs, verify that dev-up does not start obs.
5. Document in docs/dev-setup.md, dev/README.md and README.md.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Tempo was added on Martin's decision (2026-12-18) because criterion 2 needs a trace store; plan v3 has a dated note and its 'No Tempo' still holds for deployments.
Measured: core plus obs 1145 MiB idle, highest sample 1533 MiB at 1000 traces, metrics and logs per second each; budget 12 GB. dev-obs-up takes 21 s after dev-down with images present. tada's own services are not included, they do not exist yet.
Verified: smoke test over OTLP HTTP, load with telemetrygen over gRPC found in all three stores, data survives dev-down, dev-up starts only core, smoke test fails with a clear message without obs.
The collector and Loki images have no shell or HTTP client, so Grafana's healthcheck probes them and up --wait covers them.
Prometheus rejects two values for one series at the same millisecond with a 400 and the collector then drops that batch; seen only with the load generator.
Not verified: clicking the log-to-trace and trace-to-logs links in the Grafana UI (no browser available).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added the optional obs profile: OTel Collector (OTLP gRPC and HTTP) to Tempo, Prometheus and Loki, with Grafana on port 3002 and provisioned datasources. make dev-obs-up starts it with core, make dev-obs-smoke proves that a trace, a metric and a log line are found through Grafana. make dev-up still starts core only. Core plus obs uses about 1.15 GiB idle and 1.5 GiB under load. The links between logs and traces in the Grafana UI were configured but not clicked.
<!-- SECTION:FINAL_SUMMARY:END -->

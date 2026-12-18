---
id: TASK-1.7
title: Compose core profile and make targets
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T08:45:00Z'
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
- [x] #1 Profile core starts: Postgres with pgvector (databases tada, temporal and forgejo created at init), Temporal with its UI, two Forgejo instances (staging and github-standin on distinct ports), and MinIO with the buckets needed by the plan
- [x] #2 All images are pinned to explicit tags (no latest) and every service has a healthcheck
- [x] #3 make dev-up brings the stack healthy in under 2 minutes cold and under 20 seconds warm on this machine; measured times are recorded
- [x] #4 make dev-down, dev-reset (asks for confirmation, removes volumes) and dev-logs work; data survives dev-down followed by dev-up
- [x] #5 The Temporal default namespace exists and the Temporal UI is reachable
- [x] #6 Ports and measured memory use of the stack are documented
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend dev/compose/compose.yaml (profile core) with Temporal server and UI, two Forgejo instances (forgejo = staging, github-standin) and MinIO, on the ports already planned in dev/doctor/ports.go, bound to 127.0.0.1. Pin exact tags; healthcheck on every long-running service.
2. Postgres init script creates one role and database per consumer: temporal (plus temporal_visibility, which Temporal requires), forgejo and github_standin, next to tada.
3. One-shot jobs, safe to repeat on every start: Temporal schema, default namespace, MinIO buckets (transcripts, recorded-activities, artifacts, snapshots: the list in plan v3 section 1).
4. Make targets dev-up (waits until healthy), dev-down (keeps data), dev-reset (asks, then removes volumes), dev-logs.
5. Verify on this machine: cold and warm timings, data survival across down/up, reset, UI and namespace, memory use.
6. Document ports, memory and timings in docs/dev-setup.md; update dev/README.md and db/migrations/README.md.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Measured: cold 33 s without images, 12 s with images but no data, warm 8 s; about 510 MiB idle. Verified by hand: a Forgejo repo, a user on each Forgejo, a MinIO object, a Postgres row and a running Temporal workflow survive dev-down and dev-up; dev-reset deletes nothing on 'n' or without input, and removes all volumes on 'y'; Temporal UI and its API for the default namespace return 200.
Choices: MinIO uses pgsty/minio, a maintained community fork, because minio/minio is archived and its images can no longer be pulled. Forgejo is on the 15 LTS line. Temporal is 1.32.3 because 1.33.0 was one day old. temporal_visibility and github_standin databases exist besides the three named ones because Temporal and the second Forgejo need them.
Buckets are created by a post_start hook: up --wait fails on a one-shot container that nothing depends on. This needs Compose 2.30, which make doctor now checks.
The two one-shot Temporal jobs (schema, namespace) have no healthcheck; other services wait for them to complete.
Image pulls failed in the agent's shell because ~/.docker/config.json names docker-credential-desktop.exe, which was not on PATH; pulls were done with an empty Docker config. Documented in docs/dev-setup.md.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
make dev-up starts Postgres with pgvector, Temporal with UI, two Forgejos and MinIO, all pinned and health-checked, in 33 s cold and 8 s warm, using about 510 MiB idle. dev-down keeps data, dev-reset asks and then deletes it, dev-logs follows logs. Ports, logins and measurements are in docs/dev-setup.md. make doctor now requires Compose 2.30. Risk: MinIO comes from a community fork, since the original project stopped publishing images.
<!-- SECTION:FINAL_SUMMARY:END -->

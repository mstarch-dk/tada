---
id: TASK-1.13
title: Hello-path integration test on compose and kind (clean-checkout proof)
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T15:43:00Z'
labels:
  - env
  - testing
  - ci
milestone: m-0
dependencies:
  - TASK-1.3
  - TASK-1.4
  - TASK-1.8
  - TASK-1.12
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: feature
ordinal: 14000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The inner-loop environment is only real if one thin end-to-end path runs on it from a clean checkout. A trivial API plus Temporal worker that touches every backing service proves the wiring, becomes the skeleton phase 1 builds on, and is the CI proof for the clean-checkout requirement.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 cmd/api accepts a request that starts a Temporal workflow; cmd/orchestrator-worker runs an activity that writes a Postgres row, writes an object to MinIO and creates a branch in the staging Forgejo
- [x] #2 A test asserts all three side effects, run against compose (make dev-e2e) and against kind
- [x] #3 A CI job runs both from a clean runner with no manual steps and passes
- [x] #4 A Temporal replay test for the workflow is in CI
- [x] #5 End-to-end run time is recorded for both tiers
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. proto tada.v1.HelloService.StartHello; migration 00002 hello_runs; sqlc query.
2. internal/hello: workflow, one idempotent activity (Postgres row, MinIO object via the AWS S3 SDK, branch in the staging Forgejo through its REST API), Connect handler. cmd/api and cmd/orchestrator-worker wire it.
3. T0 tests: workflow test and a replay test against a recorded history in testdata, run by make test and so by the CI job test.
4. Compose: profile app with api and orchestrator-worker under air; make dev-app-up and make dev-e2e.
5. kind: deploy/Dockerfile and chart deploy/helm/tada; the seed script learns to seed kind; make kind-app and make kind-e2e.
6. One test in dev/e2e (build tag e2e) asserts the three side effects from outside, on both tiers.
7. CI jobs e2e-compose and e2e-kind that use only make targets. Prove the clean-checkout run in an isolated Docker daemon locally; the run on GitHub needs the push that TASK-1.4 waits for.
8. Record run times in docs/dev-setup.md.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented on both tiers; make dev-e2e and make kind-e2e pass on the reference machine. The replay test fails as intended when a timer is added to the workflow. A clean-checkout run in an isolated Docker daemon is in progress.

Clean checkout in an isolated Docker daemon (no images, tools or Go modules), 2026-12-18: make dev-up 37 s, make dev-e2e 2 min 37 s, passed. The same for kind has not run: with the cluster and compose stack of this machine running, the limit of 128 inotify instances per user leaves no room for a second cluster. The CI job e2e-kind will be the first clean run of it.
Kind was run only on the existing cluster: 15 s with a seeded Forgejo and the first image build finished, 9 s repeated.
Open: AC 3 and 4 need the first run on GitHub, so the push that TASK-1.4 also waits for (the SSH key is not loaded). When it passes, add e2e-compose and e2e-kind to the required checks on main, and fill in the clean time for kind in docs/dev-setup.md.

Deferred 2026-12-18 at the user's request: the first run of e2e-compose, e2e-kind and the replay test on GitHub (AC 3 and 4), and with it the clean-checkout run on kind. Resume together with TASK-1.4 once the SSH key is loaded and main is pushed.

First runs on GitHub, 2026-12-18. e2e-compose passed at once. e2e-kind failed first: MinIO refused to write with status 507, because the runner had 12 GB free and the job uses about 11 GB. The job now removes unused toolchains first, which leaves 33 GB, and passed from a clean runner: kind-up 5 min 4 s, kind-deps 50 s, kind-e2e 4 min 40 s (https://github.com/mstarch-dk/tada/actions/runs/50324443273). The replay test runs in the job test.
Adding e2e-compose and e2e-kind to the required checks waits for branch protection, see TASK-1.4.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
One request to cmd/api starts a Temporal workflow, whose activity writes a Postgres row and a MinIO object and creates a branch in the staging Forgejo. The same test in dev/e2e checks this on compose and on kind, and the CI jobs e2e-compose and e2e-kind run it from a clean GitHub runner. A replay test runs in the job test.

Verified: both jobs passed on GitHub, e2e-kind twice, after its job was changed to free disk space first. Run times are in docs/dev-setup.md.

Open elsewhere: the two jobs are not required checks yet, because branch protection needs a paid plan or a public repository (TASK-1.4).
<!-- SECTION:FINAL_SUMMARY:END -->

---
id: TASK-12.8
title: 'Environment per repository: specification, snapshot and readiness'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T10:40:00Z'
labels:
  - phase-1
  - environment
milestone: m-1
dependencies:
  - TASK-12.5
  - TASK-2
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0014-market-radar-is-the-pilot-repository.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 49000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent without working tests guesses. Building the environment inside each run would be slow and would let a run poison the next one (threat T23). The pilot also needs a fixed date, because old versions of market-radar only pass on their own date.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A specification per repository says the image, the commands for build, tests and lint, the services and the fixed date
- [ ] #2 A snapshot is built only from reviewed code on the default branch, by a job without secrets, and its hash is in the manifest
- [ ] #3 Caches are read-only in a run, shown by a test
- [ ] #4 A readiness report says whether the repository builds and tests without help, how long it takes, which tests fail or are flaky, whether AGENTS.md exists, and which secrets its CI can reach; a secret that is found blocks the repository
- [ ] #5 market-radar and each fixture repository have a specification and a report
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Specification: definitions/environments/<name>.yaml, embedded in the binary, so only reviewed tada code decides it. Says image (images/<name>.Dockerfile), install, build, lint, tests with the format of their results, services, limits and date (real, commit, or a day).
2. Source: a bare clone of the default branch that the remote names; refuses any other commit; archive without the effect of .gitattributes.
3. Snapshot: install runs in a sandbox of sandbox.Provider that reaches only the package mirror and gets no secret. Its result comes out as one tar, which goes unopened into an image. The image ID covers base, dependencies, specification and commit, and is the hash for run_manifests.environment_sha256.
4. Run: root file system read-only, so the tar is too; each run unpacks its own copy into memory. No change to internal/sandbox.
5. Environment: Start, Run, Test, Install, Put, Close for the gates (TASK-12.9); Sandbox and Prepare for the agent (TASK-12.7). Test results are read per test from go test -json or JUnit.
6. Fixed date with libfaketime as an offset, so time goes on and file timestamps fit.
7. Readiness: several rounds in new sandboxes without package sources; durations, failed and flaky tests, AGENTS.md, secrets of CI from the workflows and the API of the host, gitleaks over the history. A secret blocks.
8. cmd/env-builder as the job; make environment-test; specifications and reports for market-radar and three fixtures; docs, diagrams, threat model.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.5: writable directories of a sandbox start empty and hide what the image has there, so the checkout must be copied in when a run starts. Images that declare a volume are refused unless it is a writable directory. Services of a repository are sandbox.Sidecar.
<!-- SECTION:NOTES:END -->

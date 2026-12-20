---
id: TASK-12.8
title: 'Environment per repository: specification, snapshot and readiness'
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:57:00Z'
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.5: writable directories of a sandbox start empty and hide what the image has there, so the checkout must be copied in when a run starts. Images that declare a volume are refused unless it is a writable directory. Services of a repository are sandbox.Sidecar.
<!-- SECTION:NOTES:END -->

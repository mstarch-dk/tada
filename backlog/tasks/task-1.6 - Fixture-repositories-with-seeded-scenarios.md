---
id: TASK-1.6
title: Fixture repositories with seeded scenarios
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - env
  - testing
milestone: m-0
dependencies:
  - TASK-1.1
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: feature
ordinal: 7000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Gates, the PR follow-up step, the merge queue and the reviewer evaluations can only be tested on repos whose defects are known in advance. Building these deterministic fixtures early lets every later task write real end-to-end tests instead of mocking.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Two fixture repos under dev/fixtures (one Go, one Node), each with a passing build, tests, lint config, a CI config and an AGENTS.md
- [ ] #2 Each has a seeded bug with an issue text file; the reproduction test fails on the base commit and passes on a documented correct fix
- [ ] #3 Each has a flaky test that fails deterministically for a seeded subset of runs (controlled by an environment variable) so flaky handling is testable
- [ ] #4 Branches exist that produce a merge conflict against main
- [ ] #5 A third fixture has tests that require a Postgres service, to exercise service sidecars
- [ ] #6 dev/fixtures/seeded-defects holds at least 5 known-bad diffs (including one that weakens or deletes tests) with a metadata file listing the expected findings
- [ ] #7 A script verifies every scenario behaves as its README says, and it passes
<!-- AC:END -->

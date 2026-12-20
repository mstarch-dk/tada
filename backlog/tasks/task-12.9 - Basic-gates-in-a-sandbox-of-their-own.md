---
id: TASK-12.9
title: Basic gates in a sandbox of their own
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T14:54:00Z'
labels:
  - phase-1
  - gates
  - security
milestone: m-1
dependencies:
  - TASK-12.2
  - TASK-12.8
references:
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 50000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A result that comes from the agent's own sandbox proves nothing (threat T18). Which gates phase 1 runs is not decided yet (docs/architecture/pipeline.md). The full set and the independent reviewer are phase 2, so the approver must be able to see what was not checked: in the baseline, three of twelve patches were wrong although every test passed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 It is recorded which gates phase 1 runs and how many tries the agent gets
- [x] #2 Build, tests, lint and secret scan run in a new sandbox, from the committed tree and the trusted environment
- [x] #3 For a bug fix, a new test fails before the change and passes after it
- [x] #4 Known failures of main are recorded before the run and are told apart from new ones; a test that is missing from the report is a failure
- [x] #5 A patch that touches a protected path or a refused kind of file is stopped
- [x] #6 Fixtures that skip a test, write a false report or delete a test fail their gate
- [x] #7 Each result is stored with its evidence and tree hash, and lists what was not checked
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. New package internal/gates: reads two commits from a bare clone of tada's own, without git attributes, and makes the trees to test itself.
2. Gates in order, and what stops early: changed_files (protected paths, refused types, links, files under keep), secrets, build, lint, tests, reproduction, existing_tests. Each stage in a sandbox of its own.
3. tests: the tree as committed, compared with the outcomes of main recorded before the run. reproduction: the tests of the change on the old code must fail. existing_tests: the tests of main on the new code.
4. Baseline: outcomes of the base commit, stored once per environment and tree in artifacts and used again.
5. Results in gate_results with one evidence object per step; no migration needed.
6. Definitions: refused-files, test_files in the environment specifications, gitleaks in the toolchains.
7. ADR-0023 for the set of gates and the number of tries (3). Update pipeline.md, threat model, READMEs.
8. Tests: unit tests, and make gates-test with fixtures that cheat.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence: #1 ADR-0023. #2, #3, #4, #6 and #7: make gates-test under gVisor on 4d66f6b, with a real Postgres and MinIO. #5: the same, and the unit tests of the changed-files gate. On 0f0b21d with main merged in: make test generate-check lint helm-lint supply-chain-due secrets, make dev-e2e and make kind-e2e passed. orchestrator-worker now also reads the bucket artifacts. Not measured: the time of one try on market-radar, estimated at 22 minutes.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
internal/gates runs seven gates on the commit of an agent, in new sandboxes and from the trusted environment, and stores each result with its evidence and tree hash and with what was not checked. ADR-0023 records the set of gates and three tries. Changes that skip or delete a test, write a false report or touch a protected path fail their gate. No workflow uses the gates yet; TASK-12.10 [Fixed bug-fix flow] will. Snapshots made before must be built again. Known limits are in internal/gates/README.md.
<!-- SECTION:FINAL_SUMMARY:END -->

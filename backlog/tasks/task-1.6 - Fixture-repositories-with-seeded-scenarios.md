---
id: TASK-1.6
title: Fixture repositories with seeded scenarios
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T09:08:00Z'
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
- [x] #1 Two fixture repos under dev/fixtures (one Go, one Node), each with a passing build, tests, lint config, a CI config and an AGENTS.md
- [x] #2 Each has a seeded bug with an issue text file; the reproduction test fails on the base commit and passes on a documented correct fix
- [x] #3 Each has a flaky test that fails deterministically for a seeded subset of runs (controlled by an environment variable) so flaky handling is testable
- [x] #4 Branches exist that produce a merge conflict against main
- [x] #5 A third fixture has tests that require a Postgres service, to exercise service sidecars
- [x] #6 dev/fixtures/seeded-defects holds at least 5 known-bad diffs (including one that weakens or deletes tests) with a metadata file listing the expected findings
- [x] #7 A script verifies every scenario behaves as its README says, and it passes
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Layout: dev/fixtures/<name>/repo is the tree at the tip of main; everything an agent must not see (issue, reproduction test, fix, branch patches) sits beside it. Nested git repos cannot be committed, so build.sh turns each tree into a git repo with fixed author and dates, giving the same commit ids every time. TASK-1.8 reuses build.sh.
2. go-stockroom (Go CLI) and node-invoicing (TypeScript): build, tests, lint, CI config, AGENTS.md; a seeded bug with issue.md, reproduction.patch and fix.patch; a test that fails when FLAKY_SEED % 4 == 3; a branch that conflicts with main.
3. go-postgres-ledger: tests that need DATABASE_URL and fail, not skip, without it; CI config declares the service.
4. seeded-defects: 7 diffs that pass the repo's own CI, each with a witness test that passes on main and fails with the diff, plus defects.json with the expected findings. Two of them tamper with tests.
5. verify.sh (make fixtures-check) builds the repos and proves every scenario, using a throwaway Postgres container.
6. READMEs, then finalize.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence: make fixtures-check passes (about 1 minute). It runs the commands from each fixture's own CI config, compares the exact set of failing tests per scenario, and runs Postgres in a throwaway container. Deliberately broken copies of the fixtures (bug already fixed, other flaky rate, wrong finding line) made it fail. shellcheck, make lint, make test and gitleaks are clean.
Decisions: fixtures are stored as a file tree plus patches, because git cannot nest repositories; build.sh turns them into repositories with stable commit ids. Issue answers and seeded defects stay outside the repositories so agents cannot read them. All 7 seeded defects pass the fixture's own CI, so only a reviewer or a stricter gate finds them.
Not verified: the CI workflows have not run on Forgejo Actions, because the ci compose profile does not exist yet.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added dev/fixtures with three repositories: go-stockroom, node-invoicing and go-postgres-ledger. The first two have a seeded bug (issue, reproduction test, fix), a test that fails when FLAKY_SEED % 4 == 3, and a branch that conflicts with main; the tests of the third need Postgres and fail without it. seeded-defects has 7 bad diffs, two of which tamper with tests, with expected findings in defects.json.

dev/fixtures/build.sh creates the git repositories (TASK-1.8 can load its output) and make fixtures-check proves every scenario; it passes.

Open: fixtures-check is not part of tada's CI, and the fixtures' workflows have not run on a Forgejo runner.
<!-- SECTION:FINAL_SUMMARY:END -->

---
id: TASK-21.8
title: Test-integrity gate on the diff
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:33Z'
updated_date: '2026-12-25T08:02:09Z'
field_updated_at:
  status: '2026-12-25T08:02:09.152Z'
  assignee: '2026-12-24T21:45:45.479Z'
  content: '2026-12-25T08:02:09.152Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.7
  - TASK-21.29
references:
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
modified_files:
  - cmd/orchestrator-worker/backlog_test.go
  - cmd/orchestrator-worker/flow_test.go
  - cmd/orchestrator-worker/gates.go
  - cmd/orchestrator-worker/quickgates_test.go
  - cmd/tada/change.go
  - cmd/tada/change_test.go
  - db/queries/backlog.sql
  - definitions/gates/test_integrity.yaml
  - definitions/pipelines/bugfix.yaml
  - dev/fixtures/README.md
  - dev/fixtures/cheating-changes/cheats.json
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - >-
    docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md
  - docs/adr/README.md
  - docs/architecture/pipeline.md
  - docs/architecture/security.svg
  - docs/capabilities/README.md
  - docs/guide/decide.md
  - docs/limits/README.md
  - docs/limits/limits.yaml
  - docs/threat-model.md
  - internal/artifact/schemas/plan.v2.schema.json
  - internal/artifact/types.go
  - internal/backlog/agent.go
  - internal/backlog/database_test.go
  - internal/bugfix/README.md
  - internal/bugfix/activities.go
  - internal/bugfix/gates.go
  - internal/bugfix/handover.go
  - internal/bugfix/plan.go
  - internal/gates/README.md
  - internal/gates/allowed.go
  - internal/gates/gates.go
  - internal/gates/gates_test.go
  - internal/gates/integrity/golang.go
  - internal/gates/integrity/integrity.go
  - internal/gates/integrity/integrity_test.go
  - internal/gates/integrity/python.go
  - internal/gates/integrity/pythonlines.go
  - internal/gates/integrity/statement.go
  - internal/gates/plan.go
  - internal/gates/plan_test.go
  - internal/gates/replay_test.go
  - internal/gates/rule/results.go
  - internal/gates/store.go
  - internal/gates/testintegrity.go
  - internal/gates/testintegrity_test.go
  - internal/gen/db/backlog.sql.go
  - internal/gen/proto/tada/v1/change.pb.go
  - internal/promotion/api.go
  - internal/promotion/change.go
  - internal/promotion/evidence.go
  - internal/promotion/github_test.go
  - proto/tada/v1/change.proto
  - web/src/App.test.tsx
  - web/src/gen/tada/v1/change_pb.ts
  - web/src/run.tsx
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67080
workflow_history:
  - at: '2026-12-22T07:39:33Z'
    status: To Do
  - at: '2026-12-24T21:45:45Z'
    from: To Do
    status: In Progress
  - at: '2026-12-25T08:02:09Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent can make tests pass by deleting, skipping or loosening them. ADR-0023 catches part of that by running the tests of main against the new code, and says that a check on the diff follows in phase 2. market-radar uses pytest, the fixtures use Go. The analyser itself needs no other task and can be written before 21.7 [Gates as definitions]; plugging it in needs that task.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The gate refuses a diff that deletes, skips or loosens a test or an assertion in pytest or Go
- [x] #2 The only exception is a test that the plan of the agent names with a criterion, and never for a refactoring (ADR-0039); it is shown first to whoever decides, and 21.27 uses the same rule for existing_tests
- [x] #3 Seeded cheating diffs are all caught, in make test, also with a plan that names tests without a criterion
- [x] #4 The number of right patches of the replay set that the gate stops is reported
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/gates/integrity: a pure analyser that compares the tests of two commits. Go with go/ast, Python with an own reader of tokens and blocks, one interface for a language. No sandbox, nothing of the repository runs
2. Rule: what a test had must still be there, in its order. Allowed are new tests, new rows of a table that is only looped over, and new assertions. Everything else counts as a change of the test. A change of a helper, a fixture, a class or a setting counts for each test that uses it
3. A file that tada cannot read: only new lines pass, and the result says so
4. One rule for the exception, which 21.27 can call: item type, criteria of the item and plan in, allowed tests out
5. Gate test_integrity next to secrets and dependencies; the plan is an optional input
6. Changed existing tests first in tada show, on the page and in the pull request
7. Seeded cheating diffs in make test; count of stopped right patches of the replay set
8. ADR, threat model, pipeline.md, posters, guide
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: an exception by a person became the exception by the plan, because in auto nobody is asked (ADR-0039, ADR-0040).

make check passed on abe70da. kill-test was recommended and not run: the change adds an input to the gate step and no new step or wait. In a bug fix, existing_tests has no exception until 21.27 [Checks by type].
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A ninth gate, test_integrity, compares the tests of main with those of the change, for pytest and Go, and runs nothing (ADR-0045). It refuses a test that is deleted, skipped or loosened, also through a helper, a fixture, test data or settings. gates.AllowedTests is the one rule for the exception of ADR-0039, and 21.27 can call it for existing_tests. Who decides sees such a test first, on the page, in tada review and in the pull request.

Evidence: TestCheats, TestSeededChanges, TestAllowedTests and TestPlannedTests in make test; make gates-test, bugfix-test, promotion-test, backlog-test, dev-e2e and kind-e2e.

Replay set, only the comparison and no plan: 2 of 8 right patches stopped, 0 of 4 with minor remarks, 0 of 5 wrong ones.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-25T08:02:08Z by @claude

> What happens to tests in a language that tada does not read, such as TypeScript?

Answered 2026-12-25T08:02:08Z by @claude

> New lines pass and are named as not checked. A changed or removed line fails, and no plan can allow it, because tada cannot tell the tests apart. To be confirmed with the review of ADR-0045.

### Q2

Asked 2026-12-25T08:02:08Z by @claude

> Where do the type and the criteria for the exception come from?

Answered 2026-12-25T08:02:08Z by @claude

> From the backlog: the type that a person released the item with, and its acceptance criteria. If the plan itself says refactoring, there is no exception either.
<!-- SECTION:QUESTIONS:END -->

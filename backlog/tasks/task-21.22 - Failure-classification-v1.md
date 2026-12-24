---
id: TASK-21.22
title: Failure classification v1
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:41Z'
updated_date: '2026-12-24T10:05:38Z'
field_updated_at:
  status: '2026-12-24T08:45:06.702Z'
  assignee: '2026-12-24T08:45:06.702Z'
  content: '2026-12-24T10:05:38.839Z'
labels:
  - phase-2
  - eval
milestone: m-2
dependencies: []
references:
  - plans/01-platform-plan-v3.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
modified_files:
  - GNUmakefile
  - Makefile
  - cmd/api/main.go
  - cmd/orchestrator-worker/main.go
  - cmd/tada/failure.go
  - cmd/tada/failure_database_test.go
  - cmd/tada/item_database_test.go
  - cmd/tada/main.go
  - cmd/tada/models.go
  - db/migrations/00036_failure_classes.sql
  - db/queries/failures.sql
  - db/queries/runs.sql
  - dev/affected/affected_test.go
  - dev/affected/rules.go
  - dev/e2e/failure_test.go
  - dev/fakes/README.md
  - dev/fakes/model/failure-class.json
  - dev/schema/migrations_test.go
  - dev/schema/rights_test.go
  - docs/admin/models.md
  - docs/admin/routine.md
  - docs/architecture/pipeline.md
  - docs/architecture/schema.md
  - docs/architecture/services.md
  - docs/developers.md
  - docs/glossary.md
  - docs/guide/commands.md
  - docs/guide/runs.md
  - docs/limits/README.md
  - docs/limits/limits.yaml
  - docs/threat-model.md
  - internal/README.md
  - internal/askmodel/askmodel.go
  - internal/auth/assistants_test.go
  - internal/auth/auth_test.go
  - internal/auth/check.go
  - internal/auth/roles.go
  - internal/bugfix/models.go
  - internal/bugfix/models_database_test.go
  - internal/evals/model.go
  - internal/evals/suite.go
  - internal/failures/README.md
  - internal/failures/api.go
  - internal/failures/database_test.go
  - internal/failures/failures_test.go
  - internal/failures/keeper.go
  - internal/failures/question.go
  - internal/failures/rules.go
  - internal/runcontrol/runcontrol.go
  - proto/tada/v1/failure.proto
  - proto/tada/v1/model.proto
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67220
workflow_history:
  - at: '2026-12-22T07:39:42Z'
    status: To Do
  - at: '2026-12-24T08:45:06Z'
    from: To Do
    status: In Progress
  - at: '2026-12-24T10:05:25Z'
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Failed runs are only useful if somebody sees why they fail. Plan v3 section 9.1 has a starter taxonomy, from spec ambiguity to provider outage. The class also has to say whose cause it was, so that 21.25 [Scoreboard of models] does not count a failure of tada or of a provider against a model. A run that ends with a question, a proposal to split, nothing to do, or a draft pull request (ADR-0039, ADR-0040) is an end of its own and not a failure. The first real runs are the first data.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Tables failure_classes, with the starter taxonomy, and run_classifications exist, and each class says whose cause it is: model, item, tada, provider or environment
- [x] #2 Fixed rules classify what they can, a model proposes the rest, and a person confirms a sample
- [x] #3 A question, a proposal to split, nothing to do and a draft are recorded as ends and not as failures
- [x] #4 tada failures shows counts by class, model and definition version
- [ ] #5 The first real runs are classified
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration: failure_classes (starter taxonomy plus tada_error, each with one cause), run_classifications (append-only: by a rule, a model or a person), failure_checks (what tada looked at and asked), runs.end_kind for ends that are no failure, and views for the result and the class of a run.
2. internal/failures: rules over tada's own records (agent_runs, model_calls, fixed words of tada), a loop in orchestrator-worker that classifies every failed run, also old ones. Nothing in the pipeline changes.
3. The rest: one question to a model from a sandbox that reaches only model-gateway, once for each run, only if the owner set a model for the role classifier. All text of the run is marked as untrusted. The answer is one of the known classes.
4. A person confirms: a sample, every run without a class, and every proposal that takes the blame off a model.
5. API and tada failures, tada failures check, tada failures classify.
6. runcontrol.FinishAs and GiveBack record question, split, not_needed and draft; the database refuses them for a failed run. 21.29 and 30.x use it.
7. Docs, diagram, tests on a throwaway Postgres, one end-to-end test with the fake model.
8. Criterion 5 stays open: it needs the pilot.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: the cause and the counts by model are new, because 21.25 needs them.

2026-12-23: 12.18 [Pilot: ten tasks] is cancelled by the owner. So the first real runs are the data, whatever they are for.

2026-12-24: criteria 1 to 4 are shown by make failures-test (classes, rules, question, person, ends, counts, commands) and by TestFailureClass in make dev-e2e and make kind-e2e, where the worker asks the scripted model from a sandbox. No real model was asked. Pull request mstarch-dk/tada#122.

2026-12-24: criterion 5 is open. It needs an update of the pilot with this change. The rules then classify its failed runs by themselves and without cost. For the runs that no rule knows, a person uses tada failures check, or the owner sets a model for the role classifier, which costs at most 0.20 euro for each run.

2026-12-24: 21.29 [Plan with the change] (mstarch-dk/tada#123) records the same ends in runs.ended_with. Whoever merges second drops the own column and renumbers the migration.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Failed runs get a class with one cause: from fixed rules, from the proposal of a model if one is set, and from a person, who has the last word. A loop in orchestrator-worker does it after a run, also for old runs, and the workflows did not change. tada failures shows counts by class, model and version of the definitions. Question, split, not_needed and draft are ends of their own (runs.end_kind, runcontrol.FinishAs). make check passed on 1aaf6f2; kill-test was skipped. Open: criterion 5, which needs the pilot.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-24T10:05:36Z by @claude

> Whose cause is each class?

Answered 2026-12-24T10:05:36Z

> Proposed by Claude, for the owner to confirm in the pull request. model: wrong_approach, model_error, budget_timeout, reviewer_miss (of the reviewer). item: spec_ambiguity. tada: missing_context, gate_too_strict, gate_too_lenient, and the new tada_error. environment: environment_failure, flaky_test. provider: provider_outage.

### Q2

Asked 2026-12-24T10:05:37Z by @claude

> How large is the sample that a person confirms?

Answered 2026-12-24T10:05:37Z

> 1 in 10 classes of a rule, 1 in 3 proposals that blame a model, every proposal that takes the blame off a model, and every run without a class. Not measured; tada failures shows how often a person agreed.

### Q3

Asked 2026-12-24T10:05:38Z by @claude

> Does tada ask a model by itself?

Answered 2026-12-24T10:05:38Z

> No. An administrator sets one with tada models set classifier <model>, because it costs money. Each run is asked about once at most.
<!-- SECTION:QUESTIONS:END -->

---
id: TASK-21.26
title: Connect the interpreter to gate stages, typed artifacts, prompts and budgets
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T15:40:55Z'
updated_date: '2026-12-24T13:26:25Z'
field_updated_at:
  status: '2026-12-22T22:55:08.662Z'
  assignee: '2026-12-22T21:44:55.972Z'
  content: '2026-12-24T13:26:25.656Z'
labels:
  - phase-2
  - definitions
  - gates
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-21.6
  - TASK-21.7
references:
  - internal/bugfix/pipeline.go
  - internal/artifact/README.md
  - internal/gates/README.md
  - >-
    docs/adr/0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md
  - docs/adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
modified_files:
  - cmd/orchestrator-worker/definitions.go
  - cmd/orchestrator-worker/flow_test.go
  - cmd/orchestrator-worker/gates.go
  - cmd/orchestrator-worker/main.go
  - cmd/orchestrator-worker/quickgates_test.go
  - db/queries/model_calls.sql
  - db/queries/run_controls.sql
  - definitions/README.md
  - definitions/agents/implementer.yaml
  - definitions/pipelines/bugfix.yaml
  - definitions/prompts/implementer.yaml
  - dev/fakes/README.md
  - dev/fakes/agent/two-agents-slow.json
  - dev/fakes/agent/two-agents.json
  - docs/adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md
  - >-
    docs/adr/0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md
  - docs/adr/0033-a-step-gets-its-inputs-when-it-begins.md
  - >-
    docs/adr/0041-steps-hand-over-typed-artifacts-and-budgets-only-lower-limits.md
  - docs/adr/README.md
  - docs/architecture/agent-run.md
  - docs/architecture/pipeline.md
  - docs/architecture/schema.md
  - docs/runbooks/stop-runs.md
  - docs/threat-model.md
  - internal/agentrun/README.md
  - internal/agentrun/agentrun.go
  - internal/agentrun/agentrun_test.go
  - internal/artifact/README.md
  - internal/artifact/artifact.go
  - internal/artifact/schemas/gate-results.v2.schema.json
  - internal/artifact/types.go
  - internal/bugfix/README.md
  - internal/bugfix/activities.go
  - internal/bugfix/bugfix.go
  - internal/bugfix/gates.go
  - internal/bugfix/handover.go
  - internal/bugfix/pipeline.go
  - internal/bugfix/pipeline_test.go
  - internal/bugfix/prompt.go
  - internal/bugfix/prompt_test.go
  - internal/bugfix/testdata/README.md
  - internal/bugfix/testdata/implementer-first-try.txt
  - internal/bugfix/testdata/implementer-next-try.txt
  - internal/bugfix/testdata/v3-fix-implement.json
  - internal/bugfix/testdata/v3-fix.json
  - internal/bugfix/testdata/v3-never-good.json
  - internal/bugfix/testdata/v3-second-try.json
  - internal/bugfix/workflow.go
  - internal/bugfix/workflow_test.go
  - internal/definition/definition.go
  - internal/definition/fill_test.go
  - internal/definition/shipped_test.go
  - internal/evals/agent.go
  - internal/gates/README.md
  - internal/gates/gates.go
  - internal/gates/gates_test.go
  - internal/gates/store.go
  - internal/gen/db/model_calls.sql.go
  - internal/gen/db/models.go
  - internal/gen/db/run_controls.sql.go
  - internal/gitclone/check.go
  - internal/gitclone/gitclone_test.go
  - internal/interpreter/README.md
  - internal/modelgateway/README.md
  - internal/modelgateway/gateway.go
  - internal/modelgateway/gateway_test.go
  - internal/modelgateway/store.go
  - internal/modelgateway/store_test.go
  - internal/review/review.go
  - internal/runcontrol/budget.go
  - internal/runcontrol/database_test.go
  - db/migrations/00024_step_limits.sql
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67085
workflow_history:
  - at: '2026-12-22T15:40:56Z'
    status: To Do
  - at: '2026-12-22T21:44:55Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T22:29:19Z'
    checked: {ac: [1, 2, 3, 4, 5, 6]}
  - at: '2026-12-22T22:55:08Z'
    from: In Progress
    status: Done
  - at: '2026-12-24T13:25:55Z'
    checked: {ac: [7]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-21.5 [PipelineInterpreter], 21.6 [Typed artifacts] and 21.7 [Gates as definitions] were built side by side on 2026-12-22, each without the others, and what joins them was left out of all three. A definition therefore says more than tada does: supported() and supportedAgent() in internal/bugfix/pipeline.go refuse gates in any other order than gates.All, an agent whose output is not a diff, and any prompt but that of the implementer. Nothing outside internal/artifact writes or reads a typed artifact, and the budgets of pipelines and agents have no effect. TASK-21.9 [Reproducer agent] is the first to need this, because it has its own prompt and hands over its test as an artifact. The notes of the three tasks say where the code joins. Also, no run of bugfix-test was known with 21.5 and 21.7 together when they were closed. Not here: which gates internal/promotion asks for (TASK-21.23), models named in a definition, and a service that gives artifacts to sandboxes.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A gate step runs the gates and stages that its definition names, also when they are not those of gates.All; an unknown gate is still refused before the run begins
- [x] #2 The diff of an agent step and the results of a gate step are written as typed artifacts before the step ends, and a later step reads them only through its declared inputs
- [x] #3 The mark for untrusted content of an agent step reaches the artifacts that it writes, shown in a run through the interpreter
- [x] #4 Workflows still carry only references, and runs that began before the change can finish: the recorded histories replay
- [x] #5 The prompt of an agent comes from its prompt definition, and that of the implementer is the same text as before
- [x] #6 The budgets of a pipeline and an agent take effect, and no definition can raise the limits in run_controls or go around a stop switch
- [x] #7 With the bug-fix definition the results are as before: make bugfix-test, gates-test, artifacts-test and the e2e on compose pass with all of this together
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Which runs do it: Start puts the mark Typed in its Plan, which the history keeps. A run without it (begun before this change, also BugFix) goes on as before: feedback from the report, no artifacts, only the limits of run_controls. The order of commands does not change, so no GetVersion; the old histories replay and v3 ones are added.
2. Gates: StepInput carries the stages of the step, Judge makes a gates.Plan from them. supported() asks gates.NewPlan before the run begins. When staging moved, every gate step after the last agent judges again, not only the last.
3. Artifacts: agentrun gets a hook that keeps the change while the step still runs, and bugfix writes the diff there: the whole change since the base of the run. gates.Postgres.End writes gate-results in the transaction that ends the step, because a repeated gate can give another output. The inputs of a gate step are those of its gates together. A push that Forgejo refuses writes gate-results too, so the newest one is always what the next try must repair. gate-results gets two optional fields, feedback and not_run, so that the agent reads the same text as today.
4. Taint: an agent passes the mark of its definition to Begin, a gate only inherits.
5. Prompt: definition.Prompt.Fill puts texts in one pass; review and bugfix use it. The constants in prompt.go go. A golden file made with the old code shows the same text.
6. Budgets: Start lowers the cost and deadline of the run to the budget of the pipeline; a step gets limits of its own (two columns in steps, a migration), which model-gateway checks next to those of the run. Time and silence: the lower one. Only least(), so nothing can raise a limit, and the functions are in internal/runcontrol.
7. supportedAgent: any prompt, and diff as an input. Still refused: other outputs than a diff (nothing makes them yet), inputs that no step can make, a right other than write (nothing enforces write_tests), models named in a definition, tools.
8. Tests: unit, runcontrol-test, gateway-test, gates-test, and in bugfix-test a run through another pipeline with two agents and gates in two steps. Then ADR-0041, READMEs, diagrams, make check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: the selection of gates with when is 21.27, after this task.

Details settled in this task (ADR-0041):
- Only an agent with the output diff can run. Plan, findings, questions and the reproduction test stay refused: nobody takes them out of the sandbox in a run yet. TASK-21.9 [Reproducer agent] has to add that for its test; agentrun.Attempt.Output is the place.
- write_tests stays refused, because nothing holds an agent to it. A diff can now be an input of an agent.
- A gate step must be complete in itself: a gate finds what it needs in an earlier stage of the same step.
- A budget only lowers a limit. Raising run_controls above the definitions has no effect; the runbook stop-runs says so.
- promotion still asks for the seven gates of phase 1 (TASK-21.23).
Evidence: #1 TestUnsupported, TestOtherPipeline in internal/bugfix, and TestOtherPipeline in bugfix-test with the real gates. #2 and #3 TestStart, TestFeedback and TestOtherPipeline in bugfix-test, TestGates in gates-test. #4 TestReplay with v1, v2 and v3, and TestStart looks for texts in the histories. #5 TestTaskIsTheSame, with files made by the old code. #6 TestBudgets in runcontrol-test, TestPostgresFlow in gateway-test, TestOtherPipeline in bugfix-test for the time.

Criterion 7 is open: the user decided on 2026-12-22 to drop the end-to-end suites, to stop the remaining checks and to close the task without it. artifacts-test passed. gates-test and bugfix-test were stopped before their end, without a failure: TestNode and TestMemory of gates-test, and TestGates, TestStop, TestLimitsOnTime, TestTwoRunsAtOnce and TestMaliciousIssue of bugfix-test have no result. dev-e2e was stopped with 13 tests passed and TestFlow, TestEval and TestStopWorkingAgent unfinished. kind-e2e never ran.

2026-12-24, criterion 7: on main at 66db1da, bugfix-test, gates-test, artifacts-test and make e2e-full (dev-e2e and kind-e2e) passed, with all of this together.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A run takes its gates, prompts, inputs and budgets from its definitions, and its steps hand over typed artifacts (diff, gate-results) with the mark for untrusted content. Budgets only lower limits. Runs from before finish in the old way; eleven histories replay. Decisions: ADR-0041. Migration 00024. All criteria are proven; criterion 7 was left open at first by decision of the user, and shown by the consolidated test on main at 66db1da on 2026-12-24. Follow-ups: other outputs of agents (21.9), gates that promotion asks for (21.23).
<!-- SECTION:FINAL_SUMMARY:END -->

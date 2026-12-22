---
id: TASK-21.26
title: Connect the interpreter to gate stages, typed artifacts, prompts and budgets
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T15:40:55Z'
updated_date: '2026-12-22T21:44:55Z'
field_updated_at:
  content: '2026-12-22T21:44:55.972Z'
  status: '2026-12-22T21:44:55.972Z'
  assignee: '2026-12-22T21:44:55.972Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-21.5 [PipelineInterpreter], 21.6 [Typed artifacts] and 21.7 [Gates as definitions] were built side by side on 2026-12-22, each without the others, and what joins them was left out of all three. A definition therefore says more than tada does: supported() and supportedAgent() in internal/bugfix/pipeline.go refuse gates in any other order than gates.All, an agent whose output is not a diff, and any prompt but that of the implementer. Nothing outside internal/artifact writes or reads a typed artifact, and the budgets of pipelines and agents have no effect. TASK-21.9 [Reproducer agent] is the first to need this, because it has its own prompt and hands over its test as an artifact. The notes of the three tasks say where the code joins. Also, no run of bugfix-test was known with 21.5 and 21.7 together when they were closed. Not here: which gates internal/promotion asks for (TASK-21.23), models named in a definition, and a service that gives artifacts to sandboxes.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A gate step runs the gates and stages that its definition names, also when they are not those of gates.All; an unknown gate is still refused before the run begins
- [ ] #2 The diff of an agent step and the results of a gate step are written as typed artifacts before the step ends, and a later step reads them only through its declared inputs
- [ ] #3 The mark for untrusted content of an agent step reaches the artifacts that it writes, shown in a run through the interpreter
- [ ] #4 Workflows still carry only references, and runs that began before the change can finish: the recorded histories replay
- [ ] #5 The prompt of an agent comes from its prompt definition, and that of the implementer is the same text as before
- [ ] #6 The budgets of a pipeline and an agent take effect, and no definition can raise the limits in run_controls or go around a stop switch
- [ ] #7 With the bug-fix definition the results are as before: make bugfix-test, gates-test, artifacts-test and the e2e on compose pass with all of this together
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
<!-- SECTION:NOTES:END -->

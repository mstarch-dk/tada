---
id: TASK-21.5
title: PipelineInterpreter on Temporal
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:31Z'
updated_date: '2026-12-22T15:39:25Z'
field_updated_at:
  status: '2026-12-22T15:39:25.147Z'
  assignee: '2026-12-22T11:57:46.886Z'
  content: '2026-12-22T15:39:25.148Z'
labels:
  - phase-2
  - definitions
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - plans/01-platform-plan-v3.md
  - internal/bugfix/README.md
  - >-
    docs/adr/0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67050
workflow_history:
  - at: '2026-12-22T07:39:31Z'
    status: To Do
  - at: '2026-12-22T11:57:46Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T12:51:38Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-22T15:39:25Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Definitions are worth nothing until something runs them. The interpreter replaces the fixed order in internal/bugfix/workflow.go with one that reads a pipeline definition, and must keep the rules of plan v3 section 12: references instead of payloads, a child workflow or one heartbeating activity per agent step, continue-as-new for long loops, versioned interpreter code and replay tests against recorded histories. Runs under way must not break. Until 21.4 [platform-config] exists, definitions come from embedded files.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The interpreter runs the steps agent, loop_until, gate and human_approval from a pipeline definition; await_input, promote and pr_followup have a place to plug in
- [x] #2 Each agent step is a child workflow, and workflows carry only references
- [x] #3 The recorded histories in internal/bugfix/testdata still replay, or a change is versioned with workflow.GetVersion
- [x] #4 The bug-fix definition passes make bugfix-test and the e2e on compose and kind with the same results as the fixed flow
- [x] #5 A loop longer than its limit continues as new, shown in a test with the Temporal test suite
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. New package internal/interpreter: walks the steps of a definition.Pipeline inside a workflow, with one handler per kind of step. It owns the order, the rounds of loop_until and pr_followup, the repeat of an agent after await_input, and continue-as-new at the start of a round. It knows nothing of git, gates or the database.
2. internal/bugfix: a new workflow type Pipeline, with handlers for agent, gate and human_approval, and promote as the hand-over to internal/promotion, which is what the fixed flow does. await_input and pr_followup have a place and no handler, so a pipeline with them is refused before the run starts.
3. Each agent step is a child workflow AgentStep: Implement, again after a lost sandbox, and Commit.
4. The activity Definition returns the pipeline once, so the history keeps it and a later worker with another definition cannot change a run under way. Everything else in the workflow is a reference.
5. The workflow BugFix stays unchanged and registered, only for runs that began before. A new type instead of GetVersion, because nearly every command differs. New runs start Pipeline.
6. Tests: every scenario of workflow_test.go runs on both workflows and must give the same steps, inputs and ending; a loop that continues as new; plug-in places; new recorded histories v2 also for the children; bugfix-test; e2e on compose and kind, whose search for secrets must also read the histories of the children.
7. ADR-0032, READMEs, and a diagram of the workflows in docs/architecture.
Not in this task: budgets and prompt texts from the definitions. The limits of ADR-0026 and prompt.go still count; a unit test keeps the prompt equal.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Seam to TASK-21.7 [Gates as definitions]: until it is merged, supported() in internal/bugfix/pipeline.go wants all gates in their fixed order, because the interface Gates has no stages. Afterwards a gate step can pass its stages with gates.Change.Plan.

Verified on f890f62, before the merge of 7c837ff:
- dev-e2e passed in 12m19s, kind-e2e in 6m11s, bugfix-test in 23m34s. TestKill also kills the worker in and after the new activity Definition.
- workflow_test.go runs every scenario on BugFix and on Pipeline: same steps, same inputs, same ending.
- TestReplay: the three histories v1 (BugFix, unchanged) and four new ones v2, one of them of the child workflow AgentStep. The largest content in a v2 history is 876 bytes.
- TestLongLoopContinuesAsNew: 11 rounds in 3 executions, no attempt lost or repeated. internal/interpreter tests the same order with 1, 2 and 100 rounds in one execution, and the places of await_input, promote and pr_followup.

Left for the interpreter to wire, not part of this task:
- internal/artifact (TASK-21.6): call Begin with the inputs of the agent or gate when a step begins, and Write for diff and gate-results before it ends. The Ref then belongs in StepInput and AgentResult. Until then supportedAgent refuses an agent with other inputs than work-item and gate-results, or other outputs than diff.
- The budgets of pipelines and agents have no effect: only the limits in run_controls count. The prompt still comes from prompt.go.

Merged as https://github.com/mstarch-dk/tada/pull/79. When this task was closed on 2026-12-22, no run of bugfix-test was known on main with TASK-21.7 [Gates as definitions] in it as well.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Bug-fix runs take their steps from definitions/pipelines/bugfix.yaml. The new workflow Pipeline uses internal/interpreter for the order, the rounds and continue-as-new, and each step of an agent is a child workflow, AgentStep. The history keeps the steps of the definition, so a new worker cannot change a run under way. The fixed flow BugFix is unchanged and stays only for runs that began with it. await_input and pr_followup have a place; a pipeline with them is refused before the run begins. Results are the same as before: unit scenarios on both workflows, bugfix-test, and e2e on compose and kind. ADR-0032.
<!-- SECTION:FINAL_SUMMARY:END -->

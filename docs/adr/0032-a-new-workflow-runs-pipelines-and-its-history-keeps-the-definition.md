# ADR-0032: A new workflow runs pipelines, and its history keeps the definition

- **Status:** Proposed
- **Date:** 2026-12-22
- **Deciders:** Martin Starch, by merging it

## Context

[ADR-0030](0030-a-small-definition-language-of-four-kinds-and-seven-steps.md) has a language for pipelines, and nothing runs it. TASK-21.5 [PipelineInterpreter] replaces the fixed order of the bug-fix flow with one that is read from a definition. [Plan v3, section 12](../../plans/01-platform-plan-v3.md#12-temporal-design-rules) sets the rules for Temporal: references instead of contents, a child workflow or one activity for each agent step, continue-as-new for long loops, and versioned code.

Temporal repeats a workflow from its history. So neither a new version of the worker nor a changed definition may alter the order of a run that is under way.

## Decision

**New runs use a new type of workflow, `Pipeline`. It reads its definition once, and its history keeps it. The old type `BugFix` stays as it is, only for runs that began with it.**

1. **The order is in [internal/interpreter](../../internal/interpreter/README.md),** which knows steps, rounds and continue-as-new, and nothing of git, gates or the database. What a step does is a handler for its kind, in [internal/bugfix](../../internal/bugfix/README.md).
2. **The definition is the only content in the history.** The first activity returns the steps of the pipeline, under 1 KB that tada wrote itself. Everything else is a reference or a short message for a person, as before.
3. **Each step of an agent is a child workflow, `AgentStep`:** the agent works, again in a new sandbox if one is lost, and tada commits. Its id is that of the run with the step and the attempt.
4. **A workflow continues as new only at the start of a round,** after 5 rounds, or earlier if Temporal suggests it. No child and no activity is open then. The definition, the position and the counts go along.
5. **What this version cannot do is refused before the run begins,** with the reason for a person. An example is a pipeline with `await_input`, or an agent with tools. *Note 2026-12-24: both are built.*
6. **`human_approval` waits for nobody in the workflow.** It puts the tree in staging, and `promote` ends the run. [internal/promotion](../../internal/promotion/README.md) waits for the decision and opens the pull request, as in phase 1. So `promote` must follow directly, or a later step would run without an approval.

### Where the next kinds plug in

| Kind | What its handler does | The interpreter then |
| --- | --- | --- |
| `await_input` (TASK-21.15 [Clarification loop]) | Waits for the answers, if there are questions | Lets the same agent work again, at most `max_rounds` times. *Note 2026-12-24: built. The state of the wait is in Postgres, and the workflow only sleeps until a signal* |
| `pr_followup` (TASK-21.19 [PR follow-up]) | Waits for feedback, or for the end of the pull request | Does its steps, and asks again |
| `promote` | Today, ends the run. With a follow-up, it has to wait for the approval and the pull request | Goes on, or ends |

## Consequences

- **A change of the interpreter must replay the recorded histories,** also those of version 2. If it cannot, it needs `workflow.GetVersion`.
- **A run keeps the steps that it began with.** What a step does, such as the prompt or the gates, comes from the worker of the moment, as in phase 1.
- **The budgets in definitions are not applied yet.** The limits of [ADR-0026](0026-limits-of-runs-from-the-baseline-and-three-stops.md) hold. The prompt is still the text in the code, and a unit test keeps it equal to the definition.

  *Note 2026-12-22, built by TASK-21.26 [Connect the interpreter]: budgets, prompts, gates and artifacts now come from the definitions ([ADR-0041](0041-steps-hand-over-typed-artifacts-and-budgets-only-lower-limits.md)).*

- **An older worker cannot go on with a new run.** After going back to a version before this one, such runs wait until a newer worker is there, or until somebody stops them.
- `BugFix` can be deleted when no run has it any more and Temporal has deleted their histories, 72 hours after their end.
- [pipeline.md](../architecture/pipeline.md#how-the-workflows-run-a-pipeline) has a new diagram.

## Alternatives considered

- **`workflow.GetVersion` in `BugFix`.** Made for small changes. Here nearly every command differs, so it would be two workflows in one function.
- **Only the name and hash of the definition in the history.** The workflow would have to find the same content again at each replay. The files are in the binary, so a new worker no longer has the old ones. This is possible once TASK-21.4 [platform-config] stores versions, but saves less than 1 KB.
- **One activity for each agent step, as before.** The plan allows it. A child workflow keeps the repeats after a lost sandbox out of the parent, and can later wait or take messages by itself.
- **A workflow that waits for the approval.** The state would be in Temporal and in Postgres, and a stop or a restore would have to keep both equal.

## Revisit trigger

- Definitions come from platform-config, with versions that stay available.
- A pipeline needs steps after the approval, which TASK-21.19 [PR follow-up] brings.

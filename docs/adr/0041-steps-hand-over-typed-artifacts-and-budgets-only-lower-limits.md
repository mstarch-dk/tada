# ADR-0041: Steps hand over typed artifacts, and the budgets of definitions only lower limits

- **Status:** Proposed
- **Date:** 2026-12-22
- **Deciders:** Martin Starch, by merging it

## Context

The interpreter of [ADR-0032](0032-a-new-workflow-runs-pipelines-and-its-history-keeps-the-definition.md) took only the order of the steps from a definition. The gates had to be the seven of phase 1, the prompt was a text in the code, budgets had no effect, and the typed artifacts of [ADR-0033](0033-a-step-gets-its-inputs-when-it-begins.md) were not used. Every later part of phase 2 needs these four. TASK-21.26 [Connect the interpreter] adds them, while runs that began before must still be able to end.

## Decision

**A run that starts from now on takes gates, prompts, inputs and budgets from its definitions. What a step makes is stored as a typed artifact before the step ends, and the next step finds it through its declared inputs. A budget can only lower a limit.**

1. **`Start` marks such a run, in its result.** The history keeps the mark, so no version of the worker changes its mind during a run. Runs without the mark go on as before. The workflows send the same commands as before.
2. **Artifacts stay out of the workflow,** also their references. A step asks for the newest one of each kind that its definition names, as ADR-0033 says.
3. **The worker writes the artifact `diff`,** and not the agent: the whole change since the base of the run, as the commit that tada is about to push. Its words are the last message of the agent.
4. **Gates write `gate-results` in the same transaction that ends their step.** Gates that run again after a crash can say something else, and then only one of the two may count.
5. **A commit that staging refuses, because of a protected file, writes `gate-results` too.** So the newest results are always what the next try has to repair.
6. **A gate step must be complete in itself:** a gate that needs another one finds it in an earlier stage of the same step.
7. **If staging has moved, all gate steps after the last agent judge again,** and not only the last of them.
8. **The limits of a run are the lowest of `run_controls` and its definitions.** The budget of the pipeline lowers the cost and time of the run in the database. The budget of the agent lowers cost and calls of its step, which `model-gateway` enforces, and the time and quiet time, which the worker enforces. Stops, pauses and the limit for 24 hours do not look at definitions.

### Still refused before a run begins

| In a definition | Why |
| --- | --- |
| An output other than `diff` | Nobody takes a plan or findings out of the sandbox in a run yet. *Note 2026-12-24: since TASK-21.29 [Plan with the change], `plan` is allowed next to `diff`, and as an input. The agent writes it, and tada checks and stores it.* |
| An input other than `work-item`, `gate-results` and `diff` | Follows from the line before |
| The right `write_tests`, `read` or `none` on the repository | Nothing would hold the agent to it, and without a change there is no `diff` |
| A `fallback` for a model | Nothing changes to it yet. *Note 2026-12-23: until TASK-21.30 [Model for each role], a model with a name was refused too ([ADR-0043](0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md)).* |
| Tools, packages, extra addresses | TASK-21.17 [MCP gateway] |

## Consequences

- **Raising a limit in `run_controls` above the definitions has no effect.** Raise the budget in the definition too. The [runbook](../runbooks/stop-runs.md#change-a-limit) says so.
- **Another pipeline can pass its gates and still not be promoted:** [internal/promotion](../../internal/promotion/README.md) asks for the seven gates of phase 1, until TASK-21.23 changes that. *Note 2026-12-25: no longer so. The promotion asks a change of `work` for the gates that applied to it.*
- **A change of a prompt has an effect at once,** also in runs under way: a step takes the prompt and the gates of the worker of the moment. The manifest has their hashes.
- **A change that cannot be stored as an artifact, because it is too large, ends the run** and goes to a person. The patch is kept.
- The code for runs without the mark can go when none is left.

## Alternatives considered

- **References to artifacts in the workflow.** The usual way in Temporal, and each version would have to replay it. The database already fixes the inputs of a step and keeps them for later.
- **`workflow.GetVersion` for the mark.** Two workflows and their continuations would each need it. The result of an activity does the same in one place.
- **Write `gate-results` before the step ends, on its own.** After a crash in between, the gates run again. A second result that differs could not be stored, and the run would hang.
- **Refuse a definition with a budget above `run_controls`.** Then a lower limit, set in a hurry, would stop all runs instead of making them smaller.
- **A budget that can also raise a limit.** A mistake in a definition could then spend more than the operator allows (T29).

## Revisit trigger

- An agent needs another output, such as a plan or findings.
- Two steps run at the same time (ADR-0030).

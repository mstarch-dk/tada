# internal/agentrun

Does one step of a run with an agent in tada (Think, Architect, Develop, Assure): one sandbox, one agent, one outcome. [agent-run.md](../../docs/architecture/agent-run.md) shows the flow, and [ADR-0003](../../docs/adr/0003-run-agents-with-the-openhands-agent-server.md) has the rules.

| Package | Job |
| --- | --- |
| `agentrun` | `Runner.Run` brings an agent to its end and stores what happened. It decides what the work was worth |
| [`executor`](../executor/executor.go) | The interface to an agent, with tada's own events. `openhands` is for the server of OpenHands, `fake` follows a script |
| [`agentrunner`](../agentrunner/agentrunner.go) | The program inside the sandbox: main process, workspace, requests to the agent, patch |

## What a caller must know

- **`Run` can be repeated,** and after an error or a crash it must be. It continues with the same agent from the last event that was stored. It returns an error only if trying again can help; what an agent did wrong is an `Outcome`.
- **A new attempt is a new step.** The id of the step is the id of the sandbox. A sandbox that is gone is never made again under the same id.
- **Only `Finished` may go on to the gates,** and it says nothing about the quality. The patch of other outcomes is kept for people.
- **The caller brings the context files from `main` of the product** in `Attempt.Context`. They replace those of the branch, as one commit on top of the checked-out commit. So the patch does not contain them, and it applies to the original commit.
- **`Issuer` gives the credentials of a step.** [internal/runcreds](../runcreds/runcreds.go) has them, and [internal/pipeline](../pipeline/README.md) connects it. The token for git is used once, before the agent starts, and is not stored. The agent can read the run token for `model-gateway`.
- **An environment is a value:** an image by digest, limits, and the hash of what it was built from. TASK-12.8 makes them.
- **With `Output`, the result is a file and not a change,** such as the findings of a review. `Take` gets it without secrets, checks it and stores it before the step ends. There is no patch then, and without the file the outcome is `failed`.
- **With `OutputTool`, the result is what the agent stored with that tool,** such as the drafts of a planner. There is no patch either. Whether it stored something is for the caller to look up.
- **With `Plan`, the agent also leaves a file about its change.** `Seen` gets each version while the agent works and the last one at its end, without secrets. `Take` decides about the last one of an agent that finished: it can end the run without a change, and then `Outcome.Ended` has the word. Without a file the change still counts.
- **`Keep` gets the change before the step ends,** so that the caller can write it as an artifact. A problem that it returns makes the outcome `failed`, and the patch stays.
- **`Sweep` must run every 15 seconds** in the worker, which it does. A stop takes effect within 30 seconds because of it.
- **Limits:** `MaxSteps`, `MaxTime`, `MaxQuiet` (no event of the agent) and `Until` (the end of the whole run). An agent that does not stop within `Grace` loses its sandbox, but its patch is read before.

## Outcomes

| Reason | Meaning | Status of the step |
| --- | --- | --- |
| `finished` | The agent says so, there is a patch, the file of `Output`, an `OutputTool` or a `Plan` that says why there is no change, and the last answer of the model was complete | `succeeded` |
| `interrupted` | A person stopped it | `stopped` |
| `over_limit` | Steps, time or money | `failed` |
| `failed` | The agent gave up, changed nothing, was cut off or changed its history | `failed` |
| `sandbox_limit` | Out of memory, or too many processes. Perhaps the environment is too small | `failed` |
| `sandbox_lost` | Not the fault of the agent; try a new attempt | `failed` |

## What is stored

Postgres has the position and shortened events (`agent_runs`, `agent_events`), and the manifest. Object storage has every event as the agent wrote it, and the patch. Known secrets are removed from events, but **not from the patch:** finding secrets there is the job of a gate.

**Events are claims.** The agent can write anything into them, so they are for people and never evidence.

## Adding an agent

Implement `executor.Executor`, add it to `TestExecutors` in [dev/agentrun](../../dev/agentrun/executors_test.go), and write the scenarios in its `testdata`. It must pass the same contract as the others.

## Tests

```bash
make agentrun-test                        # about 6 minutes
SANDBOX_RUNTIME=runsc make agentrun-test  # with gVisor
```

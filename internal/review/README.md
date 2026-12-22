# internal/review

The independent reviewer of tada (Think, Architect, Develop, Assure): an agent of another model family that looks for faults in a change after the gates. The reasons are in [ADR-0037](../../docs/adr/0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md). The agent and its task are in [definitions/agents/reviewer.yaml](../../definitions/agents/reviewer.yaml) and [definitions/prompts/reviewer.yaml](../../definitions/prompts/reviewer.yaml).

**No pipeline uses it yet.** `tada eval` runs it on its own: [evals/](../../evals/README.md#the-independent-reviewer).

| File | What it does |
| --- | --- |
| `review.go` | The task for the agent, the check of what it wrote, and the text for a person. Without input or output, so the same input gives the same task |
| `run.go` | `Reviewer.Review`: reads the artifacts, prepares the checkout, runs the agent and stores `review-findings` |

## What a caller must know

- **The run needs the artifacts `gate-results` and `diff` about the same tree,** written before the step begins.
- **`Review` can be repeated** after an error or a crash, with the same values, like [`agentrun`](../agentrun/README.md).
- **Only the outcome `finished` is a review.** Any other one says nothing about the change, and must never count as a pass.
- **`Stops` decides:** one finding that blocks is enough.
- **Give the agent no token for git,** and leave the address of the repository out. Then the sandbox reaches only `model-gateway`.
- **Show findings only with `Text`.** The agent read text of strangers, so its answer can have anything in it.
- **Never send findings to GitHub** unless a person has approved that text. `TestNoWayToGitHub` fails if the code that writes there imports this package or the artifacts.

## In the sandbox

| Path | What it is |
| --- | --- |
| `/workspace/repo` | The version before the change, as the only commit, without a remote |
| `/workspace/change.patch` | The change, complete. The task has at most 100 KiB of it |
| `/workspace/run` | Runs a command with the date that the repository needs |
| `/workspace/review-findings.json` | What the agent writes. Nothing else is kept |

## Tests

`make test` covers the task, the check of the answer and the safe text here, and replays the recording of the public suite in [internal/evals](../evals/agent_test.go). `make dev-e2e` runs the agent in a real sandbox with scripts (`TestEval`).

# internal/review

The independent reviewer of tada (Think, Architect, Develop, Assure): an agent of another model family that looks for faults in a change after the gates. The reasons are in [ADR-0037](../../docs/adr/0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md). The agent and its task are in [definitions/agents/reviewer.yaml](../../definitions/agents/reviewer.yaml) and [definitions/prompts/reviewer.yaml](../../definitions/prompts/reviewer.yaml).

The pipeline [work](../../definitions/pipelines/work.yaml) has it as a step after the gates, and [internal/pipeline](../pipeline/README.md#the-reviewer) says what a run does with the result. `tada eval` runs the reviewer on its own: [evals/](../../evals/README.md#the-independent-reviewer).

| File | What it does |
| --- | --- |
| `review.go` | The task for the agent, the check of what it wrote, and the text for a person. Without input or output, so the same input gives the same task |
| `run.go` | `Reviewer.Review`: reads the artifacts, prepares the checkout, runs the agent and stores `review-findings` |

## What a caller must know

- **The run needs the artifacts `gate-results` and `diff` about the same tree,** written before the step begins.
- **The artifact `plan` is optional.** The agent then reads what the author assumed, left out and changed in old tests, as claims. A plan that tada could not use is named as such. Without the artifact, the task has no word about a plan.
- **`Review` can be repeated** after an error or a crash, with the same values, like [`agentrun`](../agentrun/README.md).
- **Only the outcome `finished` is a review.** Any other one says nothing about the change, and must never count as a pass.
- **`Stops` decides:** one finding that blocks is enough.
- **A run can have lower limits than the definition.** `Job` has them, and never raises a budget.
- **Give the agent no token for git,** and leave the address of the repository out. Then the sandbox reaches only `model-gateway`.
- **Show findings only with `Text`.** The agent read text of strangers, so its answer can have anything in it.
- **The approver sees the findings through `ChangeAPI`** ([show.go](show.go)), in the service `api` only. `deliver` stores a copy under `changes/`, because that is the one place with work of a run that this service can read.
- **Never send findings to GitHub** unless a person has approved that text. `TestNoWayToGitHub` fails if the code that writes there imports this package or the artifacts.

## The tests of the criteria

If `gate-results` has criteria that tests show, the task names these tests, and the agent says for each criterion whether they fit. Without such criteria the task has no word about it.

- **It can only take away.** A criterion whose tests do not fit counts as not shown. One without a test stays so, whatever the agent says.
- **Two answers about one criterion:** the one that doubts counts. No answer goes to `not_checked`.
- **It stops nothing.** Tests that do not fit are no fault of the change; the approver sees the opinion.

## The warnings of the gates

The task names each gate that ended as `warned`, and the agent says whether what it warns about is right for this change.

- **It stops nothing by itself.** The approver sees the answer. In the modes `auto` and `plan`, a change with a warning that the reviewer did not accept becomes a [draft](../pipeline/README.md#drafts-and-notes).
- **Two answers about one gate:** the one that doubts counts. No answer goes to `not_checked`.

## In the sandbox

| Path | What it is |
| --- | --- |
| `/workspace/repo` | The version before the change, as the only commit, without a remote |
| `/workspace/change.patch` | The change, complete. The task has at most 100 KiB of it |
| `/workspace/run` | Runs a command with the date that the repository needs |
| `/workspace/review-findings.json` | What the agent writes. Nothing else is kept |

## Advice of an assistant

[handed_in.go](handed_in.go) stores what a person's own assistant found in a change that waits, and `GetChange` shows it for exactly that tree ([ADR-0037](../../docs/adr/0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md), point 8). **It must never decide anything.** So it has a table of its own, which only the service `api` may read, and a message without a field for blocking. `internal/promotion`, which writes to GitHub, does not know it.

## Tests

`make test` covers the task, the check of the answer and the safe text here, and replays the recording of the public suite in [internal/evals](../evals/agent_test.go). `make dev-e2e` runs the agent in a real sandbox with scripts (`TestEval`), and `make bugfix-test RUN='TestWork|TestReview'` as a step of a run. `make backlog-test RUN=TestHandInReview` tests the advice of an assistant, with the tool and the command.

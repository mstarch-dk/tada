# internal/evals

Measures how many patches with known faults a reviewer stops, in tada (Think, Architect, Develop, Assure). `tada eval` uses it; how to run it and write a suite is in [evals/](../../evals/README.md), who may read the cases in [ADR-0031](../../docs/adr/0031-eval-cases-live-in-a-private-repository-that-tada-cannot-read.md), and the targets in [success-criteria.md](../../docs/research/success-criteria.md).

| File | What it does |
| --- | --- |
| `suite.go` | Reads a suite. Its hash changes with everything that decides a result |
| `check.go` | Proves the verdicts with the guard checks |
| `run.go` | Asks a reviewer k times about each case |
| `model.go`, `gates.go`, `agent.go` | The reviewers: one question to a model, the gates of phase 1, and an agent of a definition |
| `recording.go` | The answers of an agent about a public suite, for `make test` |
| `score.go` | Majority, intervals and the targets of criterion 1 |
| `store.go` | Keeps evaluations in Postgres. Each repeat is also a run of tada, for `model-gateway` and its costs |

## A new reviewer

Implement `Reviewer`. It gets a `Question`, which has the task, the patch and a clone that ends with the patch. **It has no field for the verdict, the reason, a guard check or the name of the case, and must not get one.** `TestAnswersStayHere` and `TestAnswersStayHereForAnAgent` look for them in everything that reaches a sandbox.

- **An error means that the reviewer could not work.** The repeat is tried three times, and then the evaluation fails, so that an outage does not look like a bad reviewer. An answer that cannot be understood is `None`, and counts against it.
- **`SHA256` covers everything that decides how it works,** or two versions look like the same one in the results.
- **A sandbox gets no service but `model-gateway`.** A reviewer with a git host or the internet could look up the answers.

## Intervals

They are exact ones (Clopper-Pearson, 95 %) over the patches. More repeats make the majority steadier but not the interval narrower: they are of the same patches. With 5 wrong patches it stays wide, and the report shows that.

## Tests

`make test` covers all but the store and the sandboxes. `TestReplayReviewer` puts the recording of the public suite through the agent's reviewer. `make dev-e2e` runs the public suite on the local stack with the fake model (`TestEval`).

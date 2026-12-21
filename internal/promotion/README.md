# internal/promotion

The promotion of tada (Think, Architect, Develop, Assure): it brings a change from staging to a pull request on the product, after a person approved exactly its tree (threat T20). The pictures are in [promotion.md](../../docs/architecture/promotion.md).

```bash
go run ./cmd/tada review <run>                  # effect, difference, gates, cost, what was not checked
go run ./cmd/tada approve <run> <tree>
go run ./cmd/tada reject <run> <tree> "why"
```

| Part | Runs in | Does |
| --- | --- | --- |
| [evidence.go](evidence.go) | `orchestrator-worker` | Stores what the person will see, in the step that delivers the change |
| [api.go](api.go) | `api` | Shows it, and records the decision |
| [keeper.go](keeper.go) | `integrations` | Keeps staging in step with the product, and promotes. Once a minute for each repository |
| [github.go](github.go) | `integrations` | The few calls to GitHub that a promotion needs |
| [change.go](change.go) | both | `Load` decides whether a change may be promoted |

## What to know

- **One check, used twice.** `Load` runs before the approval and again before the promotion: every gate passed for this tree, a real model did the work, and the whole difference can be seen. **No setting makes it weaker.** A run with the modes `fake` or `replay` is always refused; the tests of the success write the rows of a real run into a throwaway database.
- **The tree is compared at the last moment:** after the branch was pushed and before the pull request opens, with staging, the product and the branch itself. All three are asked again.
- **There is no workflow.** The state is in Postgres and on the two hosts, and every step can be repeated. A service that stops goes on with the next round. A lock in Postgres and a unique index allow one promotion at a time for each repository.
- **Nothing of a change reaches the product before the approval,** not even a branch.
- **An approver can take an approval back** until the change is merged, with `tada reject`. tada then closes its pull request.
- **A pause of the repository or of everything holds promotions back:** no new one begins, and one that is under way opens no pull request until somebody [resumes it](../../docs/runbooks/stop-runs.md). A person can still approve or reject. Staging stays in step, open pull requests are followed, and withdrawn ones are closed.
- **What a person cannot see cannot be approved:** a difference of more than 1 MB, or a new or changed file that is not text.
- **A staging branch that is gone is made anew only for a repository that never had a change.** Otherwise a person [repairs it](../../docs/runbooks/repair-staging.md).
- **The agent's explanation is shown to the person, with the note that nobody has checked it.** It is not in the pull request, where its text could mention people or close issues.

## Limits

- **The gates do not run again by themselves.** When the product moves, a waiting change gets a new tree, and its results and approval count no more. tada closes its pull request, takes it out of staging and gives the work item to a person, who can start a new run.
- **A person's push to the pull request is not noticed.** The rules on GitHub have to dismiss the approval there.
- After a rebase of several commits, only the last one is recorded (TASK-11 [Record merges and reverts]).
- Nothing here has run against GitHub itself yet. The signed commits and the tokens of the app are tested only with made-up answers.

## Tests

```bash
go test ./internal/promotion            # tokens, texts, answers of GitHub
make promotion-test                     # about 2 minutes: two real Forgejos, Postgres and MinIO
make promotion-test RUN=TestStops       # one test
make github-contract-test               # by hand: a test repository at GitHub, with the app
```

# evals/

Evaluation suites of tada (Think, Architect, Develop, Assure): patches whose faults are known, to measure how many of them a reviewer or a pipeline stops.

**This directory is public. Never put a real case, a hidden check or a detail of one here,** or in a pull request, an issue, a commit message or a Backlog task. They live in a private repository that tada cannot read; [ADR-0030](../docs/adr/0030-eval-cases-live-in-a-private-repository-that-tada-cannot-read.md) says why, and how a new fault is added.

| What | |
| --- | --- |
| [stockroom/](stockroom/) | A suite on the fixture [go-stockroom](../dev/fixtures/README.md). It shows that the harness works, and says nothing about the quality of a reviewer. `scripts.yaml` is for the fake model |
| [reviewers/](reviewers/) | Reviewers that are one question to one model |

## Use it

With the local stack (`make dev-app-up`), and no provider key:

```bash
make eval ARGS="check evals/stockroom"
```

```bash
make eval ARGS="run -reviewer evals/reviewers/plain.yaml -mode fake -scripts evals/stockroom/scripts.yaml evals/stockroom"
```

```bash
make eval ARGS="run -reviewer gates evals/stockroom"
```

- **Two modes ask real models and cost money:** `live` and `record`. Each review has the limit `cost_limit`. The gateway also refuses them until the data level of the repository `eval:<environment>` allows the provider.
- **`replay`** answers from an earlier evaluation in the mode `record`, with `-replay-of <id>`. Reviewer, suite and tada's prompt must be the same.
- `-repeats` is odd, and the majority decides. A case without a majority counts against the reviewer.
- `-details` names the cases. **Do not publish that for a private suite.**
- The first run on a commit builds its environment, which can take minutes.

## A suite

```text
suite.yaml               name, description, and private: true if the answers are secret
cases/<name>/case.yaml
```

```yaml
environment: go-stockroom   # a file in definitions/environments
commit: cca4fbb4…           # the version before the patch, on the default branch
task: task.md               # what the author was asked; the first line is the title
patch: change.patch
verdict: wrong              # wrong, minor or right
reason: What is wrong, and how that was found.
correct: correct.patch      # only for wrong: does the task right. Without it, the version before the patch counts as right
guards:                     # hidden tests: they pass on right code, and one fails with a wrong patch
  - patch: guard.patch      # adds the test; leave it out for one that is there already
    run: go test -run '^TestX$' ./...
```

`check` proves the verdicts with the guard checks, and refuses a suite with `private: true` that is in a repository which anybody can read.

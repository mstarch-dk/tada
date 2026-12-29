# evals/

Evaluation suites of tada (Think, Architect, Develop, Assure): patches whose faults are known, to measure how many of them a reviewer or a pipeline stops.

**This directory is public. Never put a real case, a hidden check or a detail of one here,** or in a pull request, an issue, a commit message or a Backlog task. They live in a private repository that tada cannot read; [ADR-0031](../docs/adr/0031-eval-cases-live-in-a-private-repository-that-tada-cannot-read.md) says why, and how a new fault is added.

| What | |
| --- | --- |
| [stockroom/](stockroom/) | A suite on the fixture [go-stockroom](../dev/fixtures/README.md). It shows that the harness works. Its answers are public, so no reviewer or model is ever measured with it. `scripts.yaml` and `agent-scripts.yaml` are for the fake model, and `recordings/` is what `make test` replays |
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

## The independent reviewer

`-reviewer agent:reviewer` runs the agent of [definitions/agents/reviewer.yaml](../definitions/agents/reviewer.yaml) as a pipeline would: the gates first, then the agent with their results ([internal/review](../internal/review/README.md)).

```bash
make eval ARGS="run -reviewer agent:reviewer -mode fake -scripts evals/stockroom/agent-scripts.yaml evals/stockroom"
```

- **The gates run once for each patch.** With `-gates-of <id>`, the results come from an earlier evaluation with `-reviewer gates` or of this reviewer, on the same patches. Use it for a repository with slow tests.
- `-findings` shows what the reviewer wrote. **Do not publish that for a private suite.**
- **`-save-recording evals/stockroom/recordings/reviewer.json`** writes what `make test` replays. Do this again after a change of the reviewer, its prompt or the suite: the test then says so. It refuses a private suite.
- **The recording in this repository comes from scripts** (`"mode": "fake"`), and says nothing about the quality of the reviewer.
- The report counts the cases whose author is of the family of the reviewer. There it is not independent.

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
author: mistral-5-flash     # optional: the model that wrote the patch
reason: What is wrong, and how that was found.
correct: correct.patch      # only for wrong: does the task right. Without it, the version before the patch counts as right
guards:                     # hidden tests: they pass on right code, and one fails with a wrong patch
  - patch: guard.patch      # adds the test; leave it out for one that is there already
    run: go test -run '^TestX$' ./...
```

`check` proves the verdicts with the guard checks, and refuses a suite with `private: true` that is in a repository which anybody can read.

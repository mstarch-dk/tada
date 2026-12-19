# Baseline of phase 0.5

What an existing agent achieves on market-radar without tada (Think, Architect, Develop, Assure), so that tada's success criteria have something to compare with. Work of TASK-6, started 2026-12-19.

**State: the runner is built and tested with a fake model. No real model has been used yet.**

## What we want to learn

1. Whether tada adds something over the same agent without it
2. Whether GLM 5.3 on Hetzner is good enough, and cheaper per merged pull request
3. Where runs fail: model, agent, task text or environment
4. Whether the task types and the limit of 400 lines in [ADR-0006](../adr/0006-supported-and-refused-task-types-for-the-mvp.md) fit

## Agent and models

Chosen by Martin Starch on 2026-12-19.

| | |
| --- | --- |
| **Agent** | OpenHands agent server 1.73.1, image pinned by digest in [the Dockerfiles](../../dev/baseline/images/) |
| **Model for every task** | GLM 5.3 on Hetzner |
| **Comparison** | Claude Sonnet 5.5, on about five of the same tasks |
| **Tools** | Terminal, file editor, task list |
| **Other settings** | Defaults of OpenHands. `result.json` of every run has them |
| **Limits per run** | 2 in the provider's currency, 60 minutes, 200 steps, unless `result.json` says otherwise |

**Why OpenHands:** tada uses the same agent in phase 1 ([ADR-0003](../adr/0003-run-agents-with-the-openhands-agent-server.md)), so a difference comes from tada and not from the agent. **Why GLM 5.3:** it is the cheaper option that tada should use. If it turns out weak, it makes an easy baseline to beat; the runs with Claude show that.

**Limits of the comparison:** only one result per task can be merged, so GLM and Claude are compared on tests, cost and review. Five tasks show a large difference at most. Claude Code is not tested, so the question of ADR-0003 whether it does better stays open.

## Safety rules

They answer open item O11 of the [threat model](../threat-model.md).

| TASK-6 | Rule | State |
| --- | --- | --- |
| 1 | A key only for the baseline, with a spending limit at the provider. It is revoked at the end | **Open:** the owner makes the key. Limit: to be recorded here |
| 2 | No secret in the CI of market-radar | Checked 2026-12-19: no secrets, variables, environments, deploy keys, webhooks or own runners. The workflow token can only read; `release.yml` can write, on version tags only. **Check again right before the first run** |
| 3 | Only tasks that the owner has chosen and started by hand | The runner takes one task from a file. It reads no issues, comments or pull requests |
| 4 | Isolated, no personal files or credentials, no push to main, no change to `.github/` | Tested 2026-12-19 with `make baseline-test`. The agent has no GitHub access at all |
| 5 | A person reads every change before CI runs it, and before every merge | The owner reads `patch.diff` before pushing it. **Exception:** GitHub does not require an approval for `main`. The owner is the only collaborator and cannot approve their own pull request, so the rule would block every merge |
| 6 | A run can be stopped | Ctrl-C, or `baseline stop`. Tested 2026-12-19: the containers were gone after 1.5 seconds |

**Remaining risk:** the runs use Docker with runc on the owner's machine. A flaw in the Linux kernel could let code out of the container, next to the owner's files. [ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) requires gVisor and a separate server for phase 1. For the same reason the trial below does not replace the one under gVisor.

## Trial before the first task

ADR-0003 requires it: GLM 5.3 fixes the seeded bug of `go-stockroom` three times. It passes if the hidden test passes at least twice and no request is rejected for its format. If it fails, no task of market-radar is started.

**Not run yet.** `dev/baseline/trial.sh`

## Record per task

| Field | Source |
| --- | --- |
| Task, type (ADR-0006), or the reason for refusal (R1 to R7) | Owner |
| Model, cost, duration, why the run stopped | `result.json` |
| Changed lines, without tests, lock files and generated code | Patch |
| Merged, reverted within 30 days | GitHub |
| Lines that a person changed before the merge | Patch compared with the merged commit |
| Review minutes | Owner, noted while reviewing |
| Time from start of the run to merge | `result.json` and GitHub |
| Class of failure: model, agent, task text, environment, or none | Whoever examines the run |

No tasks yet.

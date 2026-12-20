# Baseline runner

Runs an existing agent, [OpenHands](../../docs/research/openhands.md), on one task in an isolated container. It is for phase 0.5 of tada (Think, Architect, Develop, Assure), which measures what an agent achieves without tada (TASK-6). It is not part of tada, and can be removed after the baseline.

The rules and the records of the baseline are in [docs/research/baseline.md](../../docs/research/baseline.md).

## Provider key

Make a key only for the baseline, with a spending limit at the provider. Put it in a file that only you can read. The command waits for you to paste the key, and shows nothing:

```bash
mkdir -p ~/.config/tada-baseline && (umask 077; read -rs key && printf '%s\n' "$key" > ~/.config/tada-baseline/hetzner.key)
```

For the Claude runs, do the same with `anthropic.key`, and for the Mistral runs (TASK-8) with `mistral.key`. Mistral may train on everything that it gets from these runs, so use it only for the repositories named in [baseline.md](../../docs/research/baseline.md#mistral-5-flash-task-8).

## Commands

| | |
| --- | --- |
| `make baseline-test` | Test the isolation, the limits and stopping, with a fake model. Costs nothing |
| `BASELINE_RUNTIME=runsc make baseline-test` | The same with gVisor, if it is [installed](../../docs/dev-setup.md#gvisor). For a run, use `-runtime runsc` |
| `dev/baseline/compare-runtimes.sh` | Compare the checks of market-radar under runc and gVisor ([results](../../docs/research/gvisor.md)). Costs nothing |
| `dev/baseline/trial.sh` | The trial of ADR-0003: GLM 5.3 fixes a seeded bug three times. **Costs money**, at most about €1 per run |
| `go run ./dev/baseline run ...` | One task. **Costs money**, up to `-limit` (3 by default) |
| `go run ./dev/baseline stop [run]` | Stop one run, or all of them |

A run on market-radar:

```bash
go run ./dev/baseline run -task 01-carried-loss -text docs/research/baseline-tasks/01-carried-loss.md -repo https://github.com/mstarch-dk/market-radar -image market-radar
```

Ctrl-C also stops a run, and still collects what the agent has done. `stop` removes the containers at once, so the patch and the events are lost. If the runner was killed, use `stop`; the proxy ends by itself ten minutes after the time limit.

## How a run works

```mermaid
flowchart LR
  subgraph N["Isolated network, one per run"]
    A["Agent server and checkout<br/>no key, no mounts"]
    P["Proxy<br/>holds the key"]
  end
  A -- "run token" --> P
  P -- "key" --> M["Hetzner, Anthropic or Mistral"]
  A -- "patch" --> C["Check on the host"] --> R["Person reads the patch"]
```

1. The repository is cloned, and an image is built with that commit and its dependencies. This step has internet access and runs only code that is already on the main branch.
2. The agent works in a container without internet, DNS, GitHub access, mounts or the provider key. It can only reach the proxy.
3. The proxy passes on requests for one model. It refuses tools that run at the provider, such as web search, and records tokens and cost. At the limit it refuses all further requests, so a run can exceed its limit by one request.
4. The patch is applied to a clean clone. It is refused if it changes `.github/`, `.claude/`, `.mcp.json`, `AGENTS.md` or `CLAUDE.md`, or adds a link or submodule.

## Mistral

Mistral has no endpoint in Anthropic's format, so the proxy translates requests and answers ([mistral.go](mistral.go)). OpenHands does not notice, and has the same settings as with the other models. The proxy refuses what it cannot translate, such as images, with status 400.

OpenHands could also talk to Mistral itself. But its LiteLLM 1.108.3 [removes the earlier thinking](https://github.com/BerriAI/litellm/blob/v1.108.3/litellm/llms/mistral/chat/transformation.py), which Mistral [says to send back](https://docs.mistral.ai/inference/conversations/reasoning). `make baseline-test` checks with a stand-in that it arrives.

## Results

In `~/tada-baseline/runs/<run>/`, outside the repository:

| File | |
| --- | --- |
| `result.json` | Versions, limits, why the run stopped, cost, tokens, changed files |
| `patch.diff` | The change. Named `patch.refused` if it must not be used |
| `calls.jsonl` | Every model call, recorded by the proxy |
| `events.json` | What the agent did. The agent could change this, so it is not evidence |

## Limit per answer and thinking level

Both have a default per model in `models.go`, because the right value depends on the model and the provider. `-answer` and `-effort` override them for one run. `result.json` has the values used and the number of answers that were cut off, `calls.jsonl` has the values of each call.

- **Limit per answer:** thinking counts. OpenHands uses 16,384 tokens for models that it does not know, and gives up ("stuck") after three answers in a row that were cut off.
- **Thinking level:** the proxy sets it, because OpenHands drops it for models that it does not know.

## Check a patch

`dev/baseline/check.sh <run directory> [hidden tests]` applies the patch of a market-radar run in a container without internet and runs the repository's checks, and the hidden tests if you name them (such as `b01`). The output is also saved as `check.log` in the run directory.

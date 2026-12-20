# The agent and market-radar under gVisor

Trial for TASK-12.1, 2026-12-19 and 2026-12-20. [ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) requires gVisor for the sandboxes of tada (Think, Architect, Develop, Assure) and has no fallback, but until now everything had run with Docker's normal runtime, runc.

## Conclusions

1. **gVisor works for both.** The agent fixed the seeded bug in three of three runs, and all checks of market-radar give the same results as with runc. ADR-0005 stays as it is.
2. **It costs some speed, not memory.** Short commands and the start of the agent server take 1.3 to 2.5 times as long. The test suite of market-radar, which takes most of the time, is not slower.
3. **At the limit on processes, gVisor stops the whole sandbox.** With runc, only new processes are refused. tada must recognise this and report it ([below](#the-limit-on-processes)).
4. **The worker should use `docker exec`** to reach the agent server in phase 1 ([below](#how-the-worker-reaches-the-agent-server)).
5. **The pilot server must repeat this.** The trial ran in WSL2, on Microsoft's kernel, and not on a Hetzner server.

## Setup

| | |
| --- | --- |
| gVisor | `release-20261214.0`, checksum verified, as the extra Docker runtime `runsc` with default settings |
| Machine | WSL2, kernel 6.6.87.2, Docker 29.9.2, 16 CPUs, 16 GB. The local stacks of tada were running too |
| Sandbox | As in the [baseline runner](../../dev/baseline/README.md): no internet, not root, no capabilities, 4 CPUs, 8 GB, 2,048 processes |
| Agent | OpenHands agent server 1.73.1, pinned by digest |
| market-radar | Commit `432f1a4`, with the image of the baseline |

How to install it is in [dev-setup.md](../dev-setup.md#gvisor).

## The agent fixes the seeded bug

Mistral 5 Flash, chosen by the owner, on the fixture `go-stockroom`:

| Run | Hidden test | Build, tests and lint | Rejected requests | Cost | Duration |
| --- | --- | --- | --- | --- | --- |
| 1 | Pass | Pass | 0 of 19 | €0.0097 | 111 s |
| 2 | Pass | Pass | 0 of 11 | €0.0064 | 88 s |
| 3 | Pass | Pass | 0 of 18 | €0.0074 | 89 s |

Three runs with runc on 2026-12-19 took 57 to 68 seconds. The model needed about the same time in both (27 to 37 seconds with runc, 34 to 40 with gVisor). The start of the agent server explains about 9 seconds of the difference: 20 to 22 seconds instead of 12. The rest was not examined.

```bash
BASELINE_ARGS="-runtime runsc" dev/baseline/trial.sh mistral-5-flash 3   # costs money
```

**Isolation:** `BASELINE_RUNTIME=runsc make baseline-test` passes. The agent reaches only the proxy, and not the internet, a name server, the metadata address, the host or the provider key. The cost limit and stopping a run work.

## The checks of market-radar

Two complete rounds, in turn with runc and gVisor. Every check passes in all four, and the outcome of each test is the same: 1,349 passed and 1 skipped. A third round was stopped, because the result was clear; its runs with runc fit the others.

| Check | runc | gVisor |
| --- | --- | --- |
| `pytest` | 344 and 487 s | 341 and 321 s |
| `mypy` | 12.0 and 12.1 s | 17.2 and 18.2 s |
| `ruff` | 0.3 s | 0.7 s |
| `lint-imports` | 0.7 s | 1.2 to 1.3 s |
| Web tests | 1.8 s | 4.0 s |
| Web build | 8.5 and 8.6 s | 11.1 and 11.5 s |
| Memory without cached files, peak | 548 and 573 MB | 564 and 541 MB |
| Memory with cached files, peak | 819 and 818 MB | 735 and 736 MB |
| Processes on the host, peak | 72 | 78 and 79 |

- **The duration of `pytest` varies by itself:** 344, 487 and 520 seconds with runc. Other work on the machine may be the cause. So the table shows that gVisor is not clearly slower, not that it is faster.
- **One warning appears only with gVisor:** in `test_import_from_the_app`, a background thread still writes after the test has ended. The test passes. It looks like a question of timing in the test, and was not examined further.

```bash
dev/baseline/compare-runtimes.sh <image> <directory for the results>
```

## The limit on processes

The limit of Docker counts processes and threads on the host. gVisor needs about two there for each process in the sandbox, so a limit of 2,048 allows about 1,000.

| In the sandbox, with a limit of 2,048 | runc | gVisor |
| --- | --- | --- |
| Normal work (checks of market-radar) | 72 | 79 |
| Far too many processes | New ones are refused, the container goes on | **The container ends with exit code 2** |

This is safe: the damage stays in the sandbox. But the run and the patch in it are lost, and an agent can cause it by accident. tada must tell it apart from a failure of the agent, and must not count on collecting results afterwards.

Also, `docker top` shows only the process of gVisor. The host does not see what runs in the sandbox, so monitoring must ask from inside.

## How the worker reaches the agent server

The server listens inside an isolated network that the host cannot reach. Both ways of ADR-0005 work under gVisor:

| | `docker exec` with `curl` | Forwarder, a second container |
| --- | --- | --- |
| Duration of a call, median of 30 | 114 ms | 16 ms |
| Opens a port on the sandbox server | No | Yes |
| Extra parts per run | None | A container and a network that is not isolated |
| Keeps a connection open for events | No, it must ask again and again | Should work; not tested |
| The sandbox reaches something new | No | Its port was closed to the sandbox, and the internet too |

**Recommendation: `docker exec`.** The worker asks every few seconds, so 0.1 seconds do not matter. It is what the baseline used in all its runs, and it needs no port. Switch when tada needs events without delay.

Rules for it:

- Call `curl -q`. Without it, `curl` reads `~/.curlrc`, which the agent can write (tested).
- Answers are claims of the agent, as before ([openhands.md](openhands.md#what-follows-from-it)). The agent runs as the same user as the server.
- Over SSH, a call takes 180 ms with a shared connection and 432 ms without, against 76 ms here. Measured in TASK-12.5 on one machine, so without the delay of a real network ([details](../../internal/sandbox/README.md#over-ssh)).

## Not examined

- A real server, where gVisor must be tested again (TASK-12.15)
- A read-only root file system with a complete run. TASK-12.5 showed only that the agent server starts with one, if `/tmp` has room for 320 MB
- Containers inside the sandbox, and gVisor in kind
- An attack on gVisor itself

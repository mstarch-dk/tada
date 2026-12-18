# Optio

Study for TASK-1.17, 2026-12-18. Input for the ADR on adopting, wrapping or building the runtime layer (TASK-1.18). It uses the same method and fit table as [openhands.md](openhands.md).

Each finding is marked with its basis: **tested** (run here), **code** (read in the source) or **docs** (claimed by the project).

## Conclusions

1. **Do not adopt Optio as tada's platform.** It is a complete product with its own database, queue, users and web, iOS and Android apps. It overlaps with the parts that tada wants to build, and has no gates with evidence and no two-tier git model.
2. **It cannot be wrapped as an executor either.** There is no small part with an API of its own, like the OpenHands agent server. The unit that runs an agent is spread over the API server, Postgres and Redis.
3. **Its designs are worth copying**, above all the [run protocol](#run-protocol) that lets an agent survive a crash of the server, and the [PR decision function](#pr-watch-loop).
4. **Its security model does not fit tada.** Agents get the real model key, and by default runs share a pod in which they can read each other's credentials (tested). The proxy that was meant to keep secrets out of the pod is disabled, because its author found that it does not work.
5. **One person maintains it.** Jon Wiggins wrote 88% of all commits, and the project stood almost still from May to August 2026.
6. **The landscape review is out of date.** Optio is no longer small: it has about 380,000 lines of code without tests. This study covers the core paths, not the whole code.

## What was examined

[`jonwiggins/optio`](https://github.com/jonwiggins/optio) at `b1e02ca`, which is release 0.29.1 of 2026-12-16 and was the newest commit on `main`. TypeScript: Fastify, BullMQ, Drizzle and Next.js.

| Part | Lines without tests |
| --- | --- |
| API server | 122,000 |
| Web interface | 77,000 |
| Android and iOS apps | 132,000 |
| Shared logic, including the reconciler | 20,000 |
| Container runtimes | 3,500 |
| Agent adapters | 2,400 |

## Licence

MIT for the whole repository, without an enterprise part. Code can be copied into tada if the licence text is kept. It is TypeScript and tada is Go, so in practice tada would copy designs, not files.

The published agent images also contain Claude Code, Codex, Gemini CLI, Copilot, Cursor and others, each with its own terms. Those belong to TASK-1.21.

## Maintenance and bus factor

Read on 2026-12-18 from the git history and GitHub.

| | |
| --- | --- |
| First commit | 2026-03-19 |
| Commits | 1,574, of which 1,380 (88%) by Jon Wiggins |
| Last 3 months | 944 commits, of which 823 (87%) by Jon Wiggins; 296 merged pull requests, of which 82 by others |
| Quiet period | 48 commits in total from May to August 2026, against 373 in September |
| Releases in the last 3 months | 55 |
| Stars, forks | 1,158 and 152 |
| Open issues and pull requests | 20 and 63 |
| Support | Version 0.x. Security fixes only for the latest release |

**The bus factor is one.** The pace also means that much of the code is recent and was written with coding agents. A fork would be more code than tada can maintain, and following upstream would mean several releases a week.

## Architecture

From code and docs.

- **One API server** does everything: HTTP and WebSocket, all workers, the PR watcher and the reconciler. It can run as several replicas.
- **Postgres** holds state, logs and encrypted secrets. **Redis** holds the BullMQ queues and live messages.
- **Reconciler.** Every state change wakes a loop that reads a snapshot of the world, calls a pure function that returns one action, and applies it only if the row has not changed since. A full pass every five minutes catches lost events.
- **Agent pods** only run commands. The API starts an agent with `kubectl exec` and reads its output.

tada uses Temporal for what the reconciler, the queues and the leases do here. It gets retries, timers and recovery without writing them.

### Run protocol

The API starts the agent under a small supervisor in the pod and then lets go of it. The agent writes to a file. Any API server can read that file from a byte position, append to the agent's input or send it a signal. Log lines and the new position are stored in one transaction, so a change of reader gives no gap and no duplicate.

**Tested:** the API was killed with `SIGKILL` while an agent was working. After a restart it attached to the same agent, which had gone on working, and the run ended normally. No command ran twice.

## Pod and worktree model

From code, except where marked.

| Topic | How Optio does it |
| --- | --- |
| Pod | Long-lived, one per repository and set of access rights. It clones once and then sleeps |
| Run | A git worktree in that pod, on the branch `optio/task-<id>`. Two runs per pod by default |
| Scaling | Up to 20 pods per repository, by StatefulSet |
| End of life | A pod is removed after 10 idle minutes. A worktree that may hold unpushed work keeps its pod alive, without a limit by default |
| Retry | Prefers the same pod, where the old worktree still is. Otherwise it starts again from the pushed branch |
| Pod hardening | All capabilities dropped, no privilege escalation, default seccomp profile, no Kubernetes token. gVisor is only a suggestion in the docs; there is no setting for a RuntimeClass |
| Environment | One image per language. Setup commands run when a pod starts. No snapshots |

**Runs in a shared pod are not isolated from each other (tested).** A second task started while the first was working. It could write to the first task's worktree and read its GitHub token, model key and credential secret from `/proc`. All runs use the same Linux user.

The setting `podScope: run` gives each run its own pod and clone. tada should start there, and get its speed from snapshots and a warm pool instead of sharing.

## PR watch loop

This is the part closest to tada's PR follow-up step. Every 30 seconds Optio reads each open PR, and the reconciler picks the first rule that applies (code):

| What it sees | What it does |
| --- | --- |
| Merged, or closed without a merge | Complete or fail the task |
| Agent still working on the PR | Wait |
| Merge conflict | Resume in a new session, with instructions to rebase |
| CI has just failed | Resume the same session. On GitHub the prompt only says that CI fails; on GitLab it includes the end of the failed logs |
| CI has just passed | Start a review agent, if switched on |
| CI passed, approved if a review is required, no change request | Merge, if switched on. It reads everything again first and passes the commit it checked |
| A reviewer requests changes | Resume with the review text and the last five line comments |

Automatic resumes stop after 10, until a person steps in. A resume is off by default.

**What the test showed**

| Event | Result |
| --- | --- |
| CI fails | Works: a new commit was pushed within 6 seconds of the failure. The normal wait is up to 30 seconds |
| A reviewer requests changes | **Does not work.** Nothing happened in 140 and in 100 seconds, in two attempts |
| A conflict that the agent does not solve | The agent was started again every 30 seconds, 7 times in 200 seconds |
| Approved and CI passes | Merged within 10 seconds |

**Why change requests are lost (code).** The rule fires when the review status differs from the one stored. But the watcher stores the new status just before it wakes the reconciler, so the two are always equal. The same fault in the CI rule was [reported](https://github.com/jonwiggins/optio/issues/852) and fixed; that report also names the review rule, which is still broken in 0.29.1.

**Lessons for tada's follow-up step**

- Store the event that was handled, such as a review id or a failed commit, next to the action. Do not compare a status with a copy that something else also writes. A Temporal workflow that receives each event as a signal avoids the problem.
- Cap retries per cause, and wait between them. Ten starts in five minutes cost money and solve nothing.
- Line comments without a formal change request are ignored. tada should decide what to do with them.

## Agent adapters

From code; only Claude Code was run.

An adapter has four jobs: say which secrets it needs, build the environment and files, parse the output line by line, and give the result. There are adapters for Claude Code, Codex, Copilot, Gemini, OpenCode, Cursor, OpenClaw and Pi. Each is 80 to 350 lines, which shows that **tada can write its own adapters cheaply**.

The cost is in the differences between the CLIs:

- The command lines are not in the adapter but in one long function in the task worker.
- Only Claude Code reads MCP servers from the repository's `.mcp.json`; every other CLI needs its own file.
- Each CLI has its own way to set the model endpoint.
- The exit code cannot be trusted. Claude Code can end with 0 after an API error, so the adapter reads the last result event.
- Optio finds the PR by parsing the agent's tool calls. tada should create the PR itself, so that the agent needs no GitHub access.

## Security posture

- **Credentials reach the agent.** The model key is an environment variable of the agent. With a GitHub App, the pod gets tokens for one repository that expire after an hour; with a personal token it gets that token (tested).
- **The secret proxy is disabled.** An Envoy sidecar was meant to add credentials outside the agent container. The source now says that it "does NOT provide secret isolation", because it cannot look into TLS traffic. tada's gateways avoid this: the agent talks to the gateway itself, with a run token.
- **Egress.** The Helm chart has a network policy, off by default. It blocks private addresses but always allows the whole internet on ports 80 and 443.
- **Budgets** are monthly and stop new runs only. A running agent is not stopped.
- **The API can start processes in every pod**, and holds all secrets.
- **No published advisories** on 2026-12-18. That says little for a young project. The project's own audits are open about their findings; the one of October 2026 lists three boundaries between tenants that were still open then.

## Fit table

`yes`: works as it is. `partial`: works with something that tada must add. `no`: missing. Rated for the whole of Optio, because no part can be used alone.

| Requirement | Fit | Why |
| --- | --- | --- |
| Egress control | partial | Network policy in the chart, off by default, with the public internet always open on 80 and 443 (code). tada would have to replace the policy to allow only its gateways |
| Run-scoped credentials | partial | GitHub App tokens are short-lived and limited to one repository (code). The model key is a stored secret that all runs share, and a run can read another's in a shared pod (tested) |
| Model base-URL override to a gateway | yes | A secret named `ANTHROPIC_BASE_URL` was enough for Claude Code (tested). Codex and OpenCode need a file in each repository (docs). It is a setting for the deployment, not for a run |
| Run manifest data | partial | The run record has the agent, model, tokens, cost, branch and PR. It has no field for the image, CLI version, base commit or prompt (tested) |
| Steering | yes | A message sent during a run was in the next model call (tested). There is also an interrupt (code), and a run can be resumed or restarted |
| Recorded activity export | partial | Logs and state changes over API and WebSocket. They come from the CLI's output and not from the model calls, and commands are cut to the first line and 120 characters (tested) |

OpenHands has `yes` for recorded activity and the same ratings otherwise. The difference that matters is not in the table: the OpenHands agent server can run inside tada's sandbox, while Optio wants to be the platform around it.

## Reuse or reimplement

| Part | Advice for tada |
| --- | --- |
| Run protocol: supervisor, output file, byte position | **Reimplement the design** in the sandbox runner. With Temporal, the byte position goes in the activity's heartbeat |
| PR rules as a pure function from snapshot to action | **Reimplement the design**, with handled events instead of stored statuses |
| Checking again just before a merge, with the expected commit | **Reimplement** in the promotion step |
| Adapter interface and the knowledge of each CLI | **Use as reference** when writing each adapter |
| Prompts for resuming after a conflict, a CI failure or a review | **Use as reference**; add the failed logs on GitHub as well |
| Worktree setup that never deletes unpushed work | **Use as reference**. One sandbox per run needs less of it |
| Reconciler, queues and leases | **Skip.** Temporal does this |
| Shared pods per repository | **Skip.** Use one sandbox per run |
| Secret proxy, API, web interface, apps | **Skip** |

## Trial run

On 2026-12-18 against the seeded bug of `go-stockroom`.

**The model was a script, not a real model.** It sent prepared commands, including the known fix. The run therefore tests Optio's pipeline and says nothing about how well an agent solves the bug. Optio runs the Claude Code CLI, so its result would mostly be Claude Code's.

**Setup.** The published images of 0.29.1 with Claude Code 2.1.310, on Optio's Docker runtime, in one container without internet. Two stand-ins: a GitHub with git, pull requests, checks and reviews, and a model gateway. Optio supports GitHub, GitLab and AWS CodeCommit, **not Forgejo**. All tokens were placeholders.

**Outcome: the bug task went from issue to merged PR.** The hidden test `TestLastPageMayBeShorter` and all other tests pass on the merged branch.

| Step | Time after start |
| --- | --- |
| Agent running, new container and clone included | 3 seconds |
| PR opened, 45 seconds of it a planned wait | 54 seconds |
| CI failure fixed and pushed | 1 minute 47 seconds |
| Merged, after the waits for the other tests | 11 minutes 43 seconds |

An earlier attempt was discarded, because the script answered with the wrong commands. When that agent ended without a PR, Optio asked for a person. Its message still said that the agent completed successfully, although the commit it pushed fails its tests.

| Resource | Value |
| --- | --- |
| Agent image with Go | 4.7 GB |
| API image | 0.65 GB |
| Memory of the API, Postgres and Redis | 360, 106 and 9 MB |

**Records:** [state changes](optio-run/events.json), [reconciler decisions](optio-run/decisions.json), and the [logs of the second task](optio-run/shared-pod-logs.json), which read the first task's credentials.

## Not examined

- **Kubernetes was read, not run.** A second kind cluster did not start, because the machine was at its limit of inotify instances (see [dev-setup.md](../dev-setup.md)). Pods, StatefulSets and the network policy are therefore rated from the code.
- A real model, and the adapters other than Claude Code.
- Review agents, jobs, persistent agents, local runs and the apps.

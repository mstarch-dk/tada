# dev/

Local development environment (plan v3 section 15):

- `compose/`: Docker Compose stack (profiles core, app, obs, auth, ci). Core has the backing services, app tada's own services, obs the telemetry and auth the login with fixed users; ci does not exist yet. Start core with `make dev-up`, and core with obs with `make dev-obs-up`; see [docs/dev-setup.md](../docs/dev-setup.md).
- `auth/`: logs you in with your real GitHub account, behind `make github-login-test`; see [auth/README.md](auth/README.md).
- `affected/`: the tool behind `make check`, `make check-plan` and `make e2e-full`. `rules.go` says which files each slow check depends on; add a rule there with every new service, slow test or directory.
- `parts/`: runs the tests of a slow suite in parts at the same time; see [Suites in parts](#suites-in-parts).
- `checktimes/`: records how long each check took, and shows the totals with `make check-times`. `GNUmakefile` in the root sends every check through it; add a new check to `TIMED` there. See [Time of the checks](#time-of-the-checks).
- `docs/`: the tool behind `make docs-site`, which writes the documentation as a site, also for <https://mstarch-dk.github.io/tada/>, and the tests that every link leads somewhere and that every page can be reached from [docs/README.md](../docs/README.md).
- `disk/`: the program behind `make disk-clean` and `make disk-timer`, which keeps the build caches small; `checktimes` uses it before a check. See [docs/dev-setup.md](../docs/dev-setup.md#keep-the-disk-from-filling-up).
- `doctor/`: the check behind `make doctor`. `ports.go` is the list of host ports the stack uses; take the port for a new service from there.
- `e2e/`: the end-to-end test behind `make dev-e2e` and `make kind-e2e`; see [docs/dev-setup.md](../docs/dev-setup.md#end-to-end-test).
- `kind/`: the local Kubernetes cluster with Cilium, behind `make kind-up`, `make kind-stop`, `make kind-down`, `make kind-test`, `make kind-policies`, `make kind-sandbox-test`, `make kind-snapshots`, `make kind-deps`, `make kind-app` and `make kind-dev`; see [docs/dev-setup.md](../docs/dev-setup.md#run-the-kubernetes-cluster).
- `live/`: development images that restart a Go service after an edit, with air in compose and with Tilt in kind; see [Hot reload](../docs/dev-setup.md#hot-reload) and [Live update in the cluster](../docs/dev-setup.md#live-update-in-the-cluster).
- `sample/`: a small HTTP service that shows both.
- `fixtures/`: small repositories with known bugs, flaky tests, conflicts and bad diffs; see [fixtures/README.md](fixtures/README.md).
- `baseline/`: runs an existing agent on one task in isolation, for phase 0.5; see [baseline/README.md](baseline/README.md).
- `mirror/`: the test behind `make mirror-test`, which checks the package mirror with throwaway containers; see [docs/dev-setup.md](../docs/dev-setup.md#package-mirror).
- `sandbox/`: the script behind `make sandbox-test`, which tests the Docker sandboxes, also over SSH; see [internal/sandbox](../internal/sandbox/README.md#tests).
- `environment/`: starts a throwaway package mirror for `make environment` and `make environment-test`; see [internal/environment](../internal/environment/README.md).
- `seed/`: the scripts behind `make dev-seed` and `make dev-seed-check`, which fill both Forgejos, and behind `make dev-protected-paths`; see [docs/dev-setup.md](../docs/dev-setup.md#seed-the-forgejos).
- `schema/`: writes the diagram of the database for `make generate`, and tests the migrations and the rights of the roles for `make migrations-test`, both on a throwaway Postgres. `database-urls.sh` has the local address for each role.
- `staging/`: starts two throwaway Forgejos and a Postgres for `make promotion-test` and `make credentials-test`, from the same compose file and seed as the local stack, which is not touched. `remove-dead.sh` removes the stacks of suites that were killed.
- `lock.sh`: makes a target wait while another worktree uses the shared compose stack or cluster, and lets only three suites on throwaway containers, and two quick checks, run at the same time; see [docs/dev-setup.md](../docs/dev-setup.md#end-to-end-test).
- `bind-tools.sh`: puts the pinned tools, such as `kubectl` and `helm`, on the `PATH` of one shell; run it with `source dev/bind-tools.sh`.
- `run-token-keys.sh`: makes the key pair for run tokens in the local stack, in `.run-token/`, and the keys for tools, in `.mcp-keys/`. Git ignores both.
- `temporal-certs.sh`: makes the certificates for Temporal in the local stack, in `.temporal-tls/`, which git ignores; see [the runbook](../docs/runbooks/change-temporal-certificates.md).
- `obs/`: the script behind `make dev-obs-smoke`, which tests the telemetry pipeline.
- `fakes/`: scripts for the mode `fake` of `model-gateway` for fake agents, and an MCP server for tests; see [fakes/README.md](fakes/README.md).
- `bugfix/`: the throwaway stack behind `make bugfix-test` and `make kill-test`; see [bugfix/README.md](bugfix/README.md).
- `agentrun/`: the test behind `make agentrun-test`, which runs OpenHands without a provider; see [docs/dev-setup.md](../docs/dev-setup.md#agent-runs-without-a-provider).
- `backlogmap/`: the tool behind `make backlog-map`, which draws the backlog by phase with its dependencies, an estimate of how much of plan v3 is done, and the next phase, in `dist/backlog-map.svg`. Graphviz lays out the graph in a container without network. `phases.yaml` holds the phases of the plan; the skill `summarize-backlog` in `.claude/skills/` runs it.
- `supplychain/`: the tool behind `make scan`, `make sbom`, `make updates` and `make supply-chain`, and the test that every image is pinned; see [docs/supply-chain.md](../docs/supply-chain.md).

## Suites in parts

`make bugfix-test` runs in three parts at the same time and `make gates-test` in two, with `dev/parts`. Each part has a throwaway stack of its own, because the tests of one stack change the same repository, pauses and limits.

- **Which test is in which part** can change from run to run: `dev/parts` divides them by the time that each took last, from the [records](#time-of-the-checks). You do not assign a new test. So a test must not need another one before it.
- **A test that did not run is a failure.** `dev/parts` compares the tests that ended with those that `go test -list` names.
- **Output:** one line when a test ends, and the whole output of a part when the part ends.
- **Places:** each part takes [one of the places for suites](../docs/dev-setup.md#end-to-end-test), so with other suites on the machine the parts run after one another.
- **One test:** `RUN=TestStart` runs without parts.

Measured on the reference machine on 2026-12-27, with the same tests before and after:

| | One after another | In parts, or in two lanes |
| --- | --- | --- |
| `make bugfix-test` | 26.9 min | 13.1 min |
| `make gates-test` | 21.0 min, beside other suites | 8.0 min |
| `make check` with nine slow suites | 58.9 min, the sum of its checks in the same run | 39.1 min |

With three places for suites and two kind clusters, at least 1.9 GB of the 15 GB of memory stayed available. The lowest point was short, while `kind-e2e` ran beside `bugfix-test`. If the machine starts to swap, use `TADA_SUITES=2`.

## Time of the checks

Every check that `make` starts leaves one line of JSON in `tada-check-times/runs.jsonl` in the git directory, which all worktrees share and git never commits. A check inside `make check` has a line of its own, with the `id` of the `make check` as its `parent`. `make check-times` adds them up by Backlog task, by check and by test; `TASK=21.7` or `SINCE=2026-12-20` shows a part.

- **Task:** from the name of the branch, such as `claude/task-21-7-gates`. A branch without a task counts under its own name. `TADA_TASK=TASK-21.7` in the environment overrides it.
- **Waiting, tests, rest:** `wait_seconds` is the time until another worktree released the stack, or a place for a test suite or a quick check was free, and `test_seconds` the time in which Go tests ran. The rest is starting containers, building images and compiling.
- **Tests:** only a suite that runs `go test -v` names each test. The others give the time of each package.
- **Not recorded:** `go test` without `make`, a check that was killed with SIGKILL, and everything in CI.
- **`"source": "transcript"`:** runs from before 2026-12-22, imported once from the transcripts of Claude sessions. They have no split and no commit, their time includes waiting for a stack, the quick checks inside `make check` are missing, and many runs by hand are too. A run by hand can include waiting for a permission.

For another question, use `jq`. The median of the rest for each check, in seconds:

```bash
jq -s 'map(select(.source == "live")) | group_by(.check) | map({(.[0].check): (map(.seconds - (.wait_seconds // 0) - (.test_seconds // 0)) | sort | .[length / 2 | floor])}) | add' "$(git rev-parse --git-common-dir)/tada-check-times/runs.jsonl"
```

`new-adr.sh` is the script behind `make adr`.

`inspect-agent.sh` shows what an agent in an OpenHands container does or did: state, timeline, changes and cost. It only reads. It is made for the runs of the baseline (TASK-6), and can be removed when tada shows its runs itself. `--help` lists all commands; the most useful are:

```bash
dev/inspect-agent.sh -w events      # follow the newest run
dev/inspect-agent.sh status 12      # limits, cost, task list and changed files of run 12
dev/inspect-agent.sh show 12 184    # event 184 of the timeline in full
```

Local secrets go in `dev/.env` (gitignored); `dev/.env.example` documents the variables.

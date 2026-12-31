# Development setup

From an empty machine to a running local stack. The [first run](#first-run) ends with a passing end-to-end test; most of what follows is reference. [dev-parity.md](dev-parity.md) says what a passing local test does and does not prove.

## Prerequisites

Linux on x86-64, either directly or in WSL2 on Windows. The steps were tested on Debian 13. macOS was not tried.

| | Needed for | Version |
| --- | --- | --- |
| Docker Engine with the Compose plugin | everything | Engine 25, Compose 2.30 or newer |
| Go | everything | 1.27 or newer; from 1.21, Go downloads the version in `go.mod` by itself |
| `git`, `make`, `curl`, `jq` | everything | any |
| `openssl` | tada's own services, the tools for kind, `make dev-obs-smoke` | any |

`make` installs all other tools at the versions pinned in `tools.mk` into `.tools/`, the first time a target needs them. Worktrees of git use the `.tools/` of the main checkout. That needs an internet connection, as does the first start of the stack.

On Debian or Ubuntu:

```bash
sudo apt-get update && sudo apt-get install -y git make curl jq openssl ca-certificates
```

**Docker.** Follow the official instructions for [Debian](https://docs.docker.com/engine/install/debian/) or [Ubuntu](https://docs.docker.com/engine/install/ubuntu/), including the Compose plugin. Then allow your user to use it, and log out and in again:

```bash
sudo usermod -aG docker "$USER"
```

Members of the group `docker` have the rights of root on the machine. Docker Desktop with WSL integration should work as well, but was not tried.

**Go.** Install the current release from [go.dev](https://go.dev/doc/install) and put `/usr/local/go/bin` on the `PATH`. The package `golang-go` of Debian 13 works too: it is older, but downloads the version that tada needs. A C compiler is not needed.

## WSL2 settings

WSL2 gives Linux half of the Windows machine's memory by default. If `make doctor` reports too little memory or CPU, put this in `%UserProfile%\.wslconfig` on Windows:

```ini
[wsl2]
memory=16GB
processors=8
```

Use at least `12GB` for obs or kind, leave Windows at least 4 GB, and do not set more processors than the machine has. Then run `wsl --shutdown` in PowerShell and start WSL again.

Free disk space inside WSL2 is only an upper limit, because the Linux disk is a file that grows on the Windows drive. `make doctor` therefore checks `C:` as well. If WSL is installed on another drive, check that one by hand. That file does not shrink when files are deleted, so [keep the caches small](#keep-the-disk-from-filling-up) from the start.

## First run

```bash
git clone git@github.com:mstarch-dk/tada.git
cd tada
make doctor   # check the machine; fix every FAIL before going on
make disk-timer  # keep the build caches small, every hour; needs systemd
make dev-up   # start the backing services
make dev-e2e  # seed, migrate, start tada's own services, and test them
```

This address needs an SSH key that GitHub knows. Without one, clone `https://github.com/mstarch-dk/tada.git`.

It worked when the last command ends with `--- PASS: TestHelloPath` and `ok  	tada/dev/e2e`. The test starts a workflow and finds the row, the object and the branch that `orchestrator-worker` made; see [End-to-end test](#end-to-end-test). If a step fails, see [Troubleshooting](#troubleshooting).

Then look around: the workflow is in the [Temporal UI](http://localhost:8233), and the branch is in the [staging Forgejo](http://localhost:3000/user/login?redirect_to=/acme/go-stockroom/branches), login `tada-admin` / `tada-admin`. The repositories are private, so without a login Forgejo answers "not found". `make dev-down` stops everything and keeps the data.

To continue with Kubernetes, which needs more memory:

```bash
make kind-up    # create the cluster
make kind-deps  # install the backing services in it
make kind-e2e   # build and install tada's own services, and run the same test
```

The compose steps were followed on an empty Debian 13 machine (a container with its own Docker) on 2026-12-18. The steps for Kubernetes have only run on the reference machine so far.

## Check the machine

```bash
make doctor
```

It checks Docker, the Kubernetes tools, memory, CPUs, disk space and the ports the stack uses.

- **FAIL** means the core profile cannot run. The command exits with an error.
- **WARN** means core can run but something else is affected, usually the `obs` or `kind` profile. The message names the profile.

| | Core profile | With obs or kind |
| --- | --- | --- |
| Memory for Docker | 8 GB | 12 GB |
| CPUs | 2, better 4 | 4 |
| Free disk | 20 GB | 50 GB |
| Tools | Docker Engine 25, Compose 2.30 | kubectl, kind and helm come with `make`, see [Kubernetes](#run-the-kubernetes-cluster) |

The memory limits come from plan v3. The CPU, disk and tool version limits are estimates, to be revised when the stack has been measured.

The ports are listed in [dev/doctor/ports.go](../dev/doctor/ports.go). Ports held by tada's own containers do not count as conflicts. In WSL2, a port used by a Windows program may not be detected.

## Keep the disk from filling up

```bash
make disk-timer           # once for each machine: clean up every hour
make disk-clean DRY=1     # show what would go
make disk-clean           # clean up now
```

Go has no limit on the size of its build cache, and Docker takes its limit from the size of the disk. The virtual disk of WSL2 is 1 TB, which can be more than the Windows drive has. So tada sets limits of its own:

| What | What stays | Change it with |
| --- | --- | --- |
| Build cache of Go | 40 GB, the most recently used. What was used in the last 3 hours always stays, so it is safe while Go runs | `TADA_GO_CACHE_GB` |
| Build cache of Docker, of all projects | 40 GB, the most recently used, and what a build or an image uses | `TADA_DOCKER_CACHE_GB` |
| Images `tada`, `tada-worker` and `tada-migrations` of [updates of the pilot](runbooks/update-pilot.md), on this machine | 3 days, and those that a container uses | |
| Images in a node of kind | all until they take 10 GB, then only those in use. The cluster fetches the others again when it needs them | |

It never deletes volumes, containers or images of other projects. With less than 50 GB free, both caches keep only 10 GB.

- **The timer** belongs to your user and runs a copy of the program in `~/.local/share/tada/`, so it needs no worktree. When the program has changed, `make doctor` asks you to run `make disk-timer` again. Set the variables above when you run it, and the timer keeps them. `make disk-timer REMOVE=1` takes it away. The results are in `~/.cache/tada/disk.log`.
- **The checks** (`make check` and each test suite) clean up first when less than 50 GB is free. If less than 20 GB is left after that, they do not start; `TADA_DISK_LEAST_GB` changes that limit, and `TADA_DISK_CHECK=no` leaves the test out. CI does neither.
- **In WSL2,** free space means what Linux can still write: the free space on `C:`, and the part of the disk file that Linux does not use.

**Worktrees share what Go compiled,** because the make targets set `GOFLAGS=-trimpath`. Compiling all packages and their unit tests in a second worktree then adds 1 MB instead of 286 MB, and takes 1 second instead of 23 (measured on 2026-12-30). `go` without make does not do this, unless you set the variable in your shell too. Paths in a stack trace then begin with `tada/` instead of the folder.

To give space back to Windows, the disk file must be compacted while WSL is stopped: `wsl --shutdown`, then `compact vdisk` in `diskpart` on `ext4.vhdx`.

## Run the local stack

```bash
make dev-up     # start the core profile and wait until it is healthy
make dev-seed   # fill both Forgejos; see below
make dev-logs   # follow all logs, or one service: make dev-logs SERVICE=temporal
make dev-down   # stop it and keep the data; also stops telemetry
make dev-reset  # stop it and delete all data, after asking
```

Everything listens on `127.0.0.1` only. The credentials are for local development.

| Service | Address | Login |
| --- | --- | --- |
| Postgres with pgvector | `localhost:5432`, database `tada` | `tada` / `tada`, the administrator |
| Temporal (gRPC), namespace `default` | `localhost:7233` | a certificate, see below |
| Temporal UI | <http://localhost:8233> | none; it only shows |
| Forgejo, staging layer | <http://localhost:3000>, SSH 2222 | `tada-admin` / `tada-admin`, after `make dev-seed` |
| Forgejo, stands in for GitHub | <http://localhost:3001>, SSH 2223 | same |
| MinIO, S3 API | <http://localhost:9000> | `tada` / `tada-minio` |
| MinIO console | <http://localhost:9001> | same |

Temporal refuses a caller without a certificate. `make dev-up` makes one for each service that needs it, in `dev/.temporal-tls/`. To change something by hand, use the `temporal` command in the container that has one:

```bash
docker compose -f dev/compose/compose.yaml --profile core run --rm temporal-namespace temporal workflow list
```

The logins of Postgres and MinIO in the table are the administrators. Services and migrations have [roles](environments.md#roles-in-postgres) and [users](environments.md#credentials-of-each-service) of their own. `make dev-up` sets them again each time, so a stack from before they existed needs no reset. `make migrations-test` tests the rights, and `make audit-test` the write-once copy of the audit log.

MinIO has the buckets `transcripts`, `recorded-activities`, `artifacts`, `snapshots` and `audit-log`. Postgres also holds the databases of Temporal (`temporal`, `temporal_visibility`) and the two Forgejos (`forgejo`, `github_standin`). They are created only when the Postgres volume is empty, so a change to `dev/compose/init/postgres.sql` needs `make dev-reset`.

### Seed the Forgejos

```bash
make dev-seed        # create what is missing; safe to repeat
make dev-seed-check  # compare both Forgejos with a fresh seed
```

Both need `curl`, `git`, `jq` and `ssh-keygen`. After seeding, each Forgejo has:

| | Staging | Stands in for GitHub |
| --- | --- | --- |
| Users | `tada-admin`, `tada-bot` for tada's services, `tada-agent` for agents, and `tada-run-admin`, which makes the users of runs | `tada-admin` and `tada-bot` |
| Organisation | `acme`; the other users can write to its repositories but not administer them | same |
| Repositories, private | the [fixtures](../dev/fixtures/README.md) with all branches | the fixtures with only `main` |
| Branches | only the bot and the admin push, only the bot merges; an agent needs a rule for its branch | `main`: no direct push; a pull request needs the approval of the admin, and the bot cannot merge one that changes a [protected path](adr/0016-protected-paths-and-dogfooding-rules.md) |
| Tags | only the bot and the admin | not protected |
| Webhook of `acme` | `http://integrations:8083/webhooks/staging` | `http://integrations:8083/webhooks/product` |

Staging also has `tada/platform-config` with the [definitions](../definitions/README.md), in an organisation where agents have no rights ([ADR-0036](adr/0036-the-owner-signs-each-version-of-the-definitions.md)). The seed signs version 1 with the key `~/.cache/tada/definitions-key`, which it makes for all worktrees, and `orchestrator-worker` copies it into Postgres. **Runs follow the newest version, and not your files.** After a change in `definitions/`, `make dev-seed` signs them as the next version, and so does `make dev-app-up`. All worktrees share one stack, so the last one that did this decides. To sign by hand, follow [the runbook](runbooks/platform-config.md) with this key and the login of `tada-admin`.

Nothing listens on the webhook addresses, so deliveries fail: `integrations` asks both hosts every 5 seconds instead, and gets webhooks in phase 3.

The API tokens and webhook secrets are written to `dev/.env.forgejo`, which git ignores. If that file is lost, `make dev-seed` replaces them. The bot and the agent have no known password; use their tokens.

`make dev-seed` never overwrites a branch. To go back to the starting state, or to load changed fixtures, run `make dev-reset`, `make dev-up` and `make dev-seed`. `make dev-seed-check` also fails when something was added, so it is meant for a stack that has not been used yet. After an intended change to the seed, update `dev/seed/expected.json` with the output of `dev/seed/check.sh --print`.

### Protected paths

```bash
make dev-protected-paths  # about 20 seconds; needs a seeded stack
```

It shows that the token of `tada-agent` can push ordinary files to the branch of its run, but none of the files in [common.txt](../definitions/protected-paths/common.txt), and that the bot cannot merge such a change on the product. It removes what it makes. [protected-paths-elsewhere.sh](../dev/seed/protected-paths-elsewhere.sh) does the same on a Forgejo without a seed. `make dev-e2e` and `make kind-e2e` run it too. If "move" fails, Forgejo runs without the setting `diff.renames`: run `make dev-up` to apply the current configuration, or `make kind-deps` in the cluster.

### Hot reload

`make dev-app-up` runs tada's own services, `api` on <http://localhost:8080>, `model-gateway` on <http://localhost:8081>, `orchestrator-worker`, `audit-copier`, `mcp-gateway` and `backlog-tools`, with hot reload. The endpoint for tools is agentgateway, on <http://localhost:8082/mcp>, with `backlog-tools` and an MCP server for tests behind it ([mcpgateway](../internal/mcpgateway/README.md)). Agents see the tools of the backlog once you have [approved them](../internal/backlogtools/README.md#a-new-environment). It starts core if needed, seeds the Forgejos and applies the migrations first. A small sample service shows how hot reload works:

```bash
make dev-sample  # run it and follow its log; Ctrl-C stops it
```

It answers on <http://localhost:8084>. Change `greeting` in `dev/sample/main.go`, save, and reload the page. [air](https://github.com/air-verse/air) compiles in the container from the mounted source and restarts the service, which takes about 0.7 s. It looks for changes every 5 seconds, because looking more often costs too much for eight services. After a compile error the old version keeps running, and the error is in the log. The first start took 20 s, including the build of the image.

air only watches the directories listed in `dev/live/air.toml`.

### Log in

`api` refuses every request without a login. The local stack has the development login: you pick one of four users, `viewer`, `operator`, `approver` or `admin`, and need no password. Each has the role of the same name, and each role includes the ones before it ([ADR-0019](adr/0019-dex-for-people-and-own-credentials-for-each-run.md#people)).

```bash
make build
bin/tada login --dev admin  # then: bin/tada whoami, people, role, logout
```

The session is in `~/.config/tada/sessions.json`. It ends 30 days after the login, or after 7 days without use. `TADA_API` is the address of another server. An assistant gets [a token of its own](assistants.md) instead.

**In a browser,** the pages with the backlog, runs, evidence and approval are at <http://localhost:8080>, with the same users. `make web-dev` shows them at <http://localhost:5173> with every edit in `web/`; see [its README](../web/README.md).

**The real login,** through Dex with fixed users instead of GitHub:

```bash
make dev-auth-up
TADA_AUTH=oidc make dev-app-up
bin/tada login
```

The users are `admin`, `approver`, `operator`, `viewer` and `stranger`, with `@tada.example` behind the name and the password `tada`. Only `admin` has a role at first; the others are refused until `admin` gives them one with `tada role grant`. `make dev-app-up` goes back to the development login.

`make dev-e2e` tests this login with the release build of `api`. `make auth-test` tests sessions, roles and the rules on approvals on a throwaway Postgres. `make github-login-test` uses your real GitHub account; see [dev/auth/](../dev/auth/README.md).

A release must not contain the development login. It is compiled only with the build tag `devauth`, and `make release-check` finds it in an image.

To stop runs, or to see why one waits, see the [runbook](runbooks/stop-runs.md). `make runcontrol-test` tests the limits and stops on a throwaway Postgres, and `make backlog-test` the rules of the [backlog](../internal/backlog/README.md). Others say how to [check the audit log](runbooks/check-audit-log.md), and how to read the transcript of a run or [change how long data is kept](runbooks/recorded-data.md).

### Keys for model providers

The local stack has none, so `model-gateway` answers only in the modes `fake` and `replay` ([below](#agent-runs-without-a-provider)). The tests do not need any. To call real models, which costs money, put `<provider>.key` files in a directory outside the repository that only you can read, and name it when starting the services:

```bash
TADA_PROVIDER_KEYS="$HOME/.config/tada/provider-keys" make dev-app-up
```

In the cluster, they are the Secret `model-provider-keys` with the same file names. Use keys made for tada, with a spending limit at the provider ([ADR-0004](adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md#credentials)).

### Agent runs without a provider

```bash
make agentrun-test  # about 2 minutes, and longer the first time, when it downloads about 3 GB
```

OpenHands fixes the seeded bug of a fixture three times, through the real `model-gateway`: with a script, then with a stand-in for Anthropic while the gateway records, and then in a new sandbox from that recording. It needs no key and costs nothing, and the containers have no internet. It starts its own Postgres and MinIO, so the local stack does not have to run and is not touched.

The modes and the rules for replay are in [internal/modelgateway/](../internal/modelgateway/README.md#modes), and the scripts in [dev/fakes/](../dev/fakes/README.md).

### Try tada as a user

The [guide for users](guide/README.md) counts here too, with these differences:

- **The client** is `bin/tada` after `make build`, or `go run ./cmd/tada`.
- **The login** needs no password: `go run ./cmd/tada login --dev operator`, and `--dev approver` for a decision. The pages are at <http://localhost:8080>.
- **A script answers in place of a model,** so nothing needs a key or costs money. That takes `--mode fake` and a script from [dev/fakes/](../dev/fakes/README.md).
- **The [models](admin/models.md)** of the roles are set by `make dev-app-up`.
- **A change made with a script can never be approved,** and tada says so. Everything before that works, also the page of the decision and rejecting.

With `make dev-app-up` and the snapshot of `make dev-snapshot`, a run from a file with a bug until its change waits for a decision:

```bash
go run ./cmd/tada run --pipeline bugfix --mode fake --script stockroom-fix-with-test acme/go-stockroom dev/fixtures/go-stockroom/bug/issue.md
```

The same with the [general pipeline](guide/runs.md#which-pipeline), the default, and with a review, whose agent has a script and a model family of its own:

```bash
go run ./cmd/tada run --type bug_fix --review always --model mistral-5-flash --mode fake --script stockroom-fix-with-test --script reviewer=review-agent-pass acme/go-stockroom dev/fixtures/go-stockroom/bug/issue.md
```

A plan from a specification, and a change of it. An administrator has to [approve the tools](../internal/backlogtools/README.md#a-new-environment) for plans once. The first script was written for the four parts of [the test](../dev/e2e/plan_test.go), so another specification needs a real model:

```bash
go run ./cmd/tada plan --mode fake --script plans-a-specification acme/go-stockroom specification.md
```

```bash
go run ./cmd/tada rework --mode fake --script reworks-a-plan --request "Do the colours too, and first." GS-12
```

With the profile `obs`, the trace of a run is in Grafana under the id of the run without hyphens. How the flow works, and its tests on a stack of their own, are in [internal/pipeline/](../internal/pipeline/README.md).

### End-to-end test

```bash
make dev-e2e   # against compose; starts and seeds what is missing
make kind-e2e  # against the cluster, after make kind-up and make kind-deps
```

Before a push, `make check` runs them when your branch requires them, and recommends them for a shared file; see [checks](checks.md). `PROTECTED_PATHS=no` or `TESTS=no` leaves out a part.

The test in [dev/e2e/](../dev/e2e/hello_test.go) starts a Temporal workflow, with the certificate of `orchestrator-worker`. An activity in `orchestrator-worker` then writes a row to Postgres, writes an object to MinIO and creates a branch in the staging Forgejo. The test looks for all three there, with its own clients. Each run leaves them behind, so `make dev-seed-check` fails afterwards; `make dev-reset` gives a clean stack. A second test shows that `model-gateway` refuses a run whose repository has the data level `none`, and that it answers the same run in the modes `fake` and `replay`. It reaches no provider. [TestFlow](../dev/e2e/flow_test.go) leads a work item to staging with one `tada run`, and looks for the trace; for that, `make dev-e2e` also starts the profile `obs`. On kind it also deletes the pod of the agent while it works, and looks for a second agent; `make kind-e2e` first starts the job `env-builder` of the cluster and waits until it has published the snapshot (`make kind-snapshots`); otherwise it runs every five minutes. The test of the rights shows that Postgres, Temporal, MinIO and Forgejo refuse what a service does not need, and another one finds an entry of the audit log in its write-once copy. Another one starts sandboxes and shows that they reach only `model-gateway`, `forgejo` and, if permitted, `package-mirror` and agentgateway. [TestTools](../dev/e2e/tools_test.go) approves a tool of the MCP server for tests and calls it from a sandbox.

The slow tests run side by side. TestFlow has one of the two places for runs, and TestStopWorkingAgent and TestSteerAgent take turns in the other one. A new test that starts a run needs a source of its own and must take its turn too; see `besideFlow` in [flow_test.go](../dev/e2e/flow_test.go). Tests without `t.Parallel()` normally take less than a few seconds each and run first, because TestHelloPath compares a branch that TestFlow can move, or, as TestSnapshotLogin, change something that others need. TestNoFinishedProcessesStay waits up to 15 seconds for each of the two services with git: when git fails there, no process may stay behind. To run one test on a compose stack that is up: `dev/lock.sh compose dev/e2e/run.sh -run TestFlow`.

**The services look for work as often as in production, and more often only while the end-to-end tests run.** Otherwise the two stacks keep the machine busy all day. [run.sh](../dev/e2e/run.sh) for compose and [e2e.sh](../dev/kind/e2e.sh) for the cluster start the three services again with short intervals, and set them back at the end, also after a failure or Ctrl-C.

| What | Normally | While the tests run |
| --- | --- | --- |
| `orchestrator-worker` looks for what runs left behind (`CLEAN_UP_INTERVAL`) | 15 s | 2 s |
| `integrations` looks at the repositories (`INTERVAL`); while a pull request is open, at most every 10 s | 1 min | 5 s |
| `mcp-gateway` reads the definitions of the tools (`LOOK_INTERVAL`) | 1 min | 5 s |
| `orchestrator-worker` copies the definitions (`DEFINITION_INTERVAL`) | 1 min | 5 s |

To try something by hand without waiting, use `TADA_SHORT_INTERVALS=1 make dev-app-up`; the next `make dev-app-up` without it sets them back. Expired data and the branches of deleted runs go once an hour, as everywhere.

Measured on the reference machine while no test ran, over 60 s before and 30 s after the change of 2026-12-28:

| | CPU, of 16 cores | Written to disk |
| --- | --- | --- |
| Before: compose and the kind cluster | 1.21 cores | 583 KB/s |
| After: compose with the profiles `obs` and `auth`, the cluster stopped | 0.37 cores | 92 KB/s |

In the first minutes after a suite it is more, because Docker still cleans up.

`make kind-e2e` also runs `make kind-policies`. It builds an image from the source, like production would use, and reaches the cluster through temporary port forwards. The tokens of the Forgejos in the cluster are in `dev/.env.forgejo-kind`.

**Worktrees share one compose stack and one cluster.** A target that starts, changes or stops one of them waits while another worktree does the same, and says which one; after 30 minutes it gives up. The lock is in [dev/lock.sh](../dev/lock.sh). It ends with the command, so it does not protect a stack that you use by hand, and checkouts from before 2026-12-20 do not know it. The two suites have a lock each, so one worktree can use compose while another uses kind.

**Only three suites on throwaway containers run at the same time on this machine,** over all worktrees, because each starts databases and compiles tests of its own. This covers the targets that use `dev/*/with-*.sh`, and `make baseline-test`, `make mirror-test` and `make sandbox-test`. A [part of a suite](../dev/README.md#suites-in-parts) counts as a suite. A fourth one waits for a free place, says who has the places, and gives up after 60 minutes. `TADA_SUITES=1` or another number in the environment changes the limit for that command. Checkouts from before 2026-12-22 do not know it.

**Quick checks have two places of their own.** The targets that need only a Postgres, such as `make generate-check` and `make backlog-test`, take seconds and do not wait behind a slow suite. `TADA_QUICK` changes the number. `make agentrun-test` needs only a Postgres too, but it is slow and takes a place for a suite.

**A suite removes what killed suites left behind** before it starts: throwaway stacks and sandboxes whose process is gone. Otherwise their networks stay, until Docker has no addresses left and says `all predefined address pools have been fully subnetted`. By hand: `dev/staging/remove-dead.sh`. It does not touch the local stack, the cluster or the rehearsal of the pilot. After `kill -9` of a suite, its tests may still run; the next suite then takes their stack away.

**`make dev-e2e` and `make kind-e2e` first remove what old runs left in the local Forgejo:** the branches in `acme/go-stockroom` and the blocked logins of runs that ended more than a day ago, and the branches of the hello path. Without this they grow by hundreds a day, and `orchestrator-worker` reads them. The database keeps the runs. A branch stays if a person has taken its run over or its change is still open, and all stay while a run can log in. So do not keep work in a run branch there: a change that nobody has approved for a day loses its branch.

Measured on the reference machine, 2026-12-18. The hello path itself takes about 0.5 s on both tiers.

| | Compose | kind |
| --- | --- | --- |
| Request until row, object and branch exist | 0.5 s | 0.5 s |
| `make dev-e2e` / `make kind-e2e`, when another worktree used the stack before (2026-12-20) | 87 s | 87 s |
| the same, repeated | 61 s | 56 s |
| of which the Go tests; they run at the same time, and the longest is the sandbox network | 23 s | 8 s |
| of which the protected paths | 18 s | 18 s |
| The Go tests on 2026-12-22, with flows and evaluations: one after another, and side by side | 4 min 36 s, 1 min 44 s | not measured |
| the same, while the kind cluster runs too, which makes many starts of sandboxes at once slower | 4 min 46 s, 2 min 59 s | not measured |
| Clean checkout with an empty Docker and no tools or Go modules: `make dev-up`, then `make dev-e2e` | 37 s + 2 min 37 s | see below |

A clean checkout on kind was measured on a GitHub runner, not on the reference machine: `make kind-up` 5 min 4 s, `make kind-deps` 50 s, `make kind-e2e` 4 min 40 s.

### Package mirror

`package-mirror` gives sandboxes packages for Go, npm, Python and .NET, fetched on demand from the public registries ([ADR-0021](adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md)). It starts with `make dev-up` and has no port on your machine: only containers reach it. A container needs the settings in [client.env](../deploy/package-mirror/client.env):

```bash
docker run --rm -it --network tada_default --env-file deploy/package-mirror/client.env golang:1.27.5-alpine sh
```

- **NuGet needs a file too,** because it accepts HTTP only from one: [nuget.config](../deploy/package-mirror/nuget.config). The environments of tada have it, with the variables in [dotnet.go](../internal/language/dotnet/dotnet.go). In a container of your own, mount it, name it in `RestoreConfigFile`, and set `TADA_NUGET_SOURCE=http://package-mirror:8080/nuget/v3/index.json`; `dotnet tool` wants `--configfile` too. Set `NUGET_CERT_REVOCATION_MODE=offline`, or a restore waits minutes for certificate authorities that a sandbox cannot reach.
- **See what was pulled:** `docker compose -f dev/compose/compose.yaml logs --no-log-prefix package-mirror | grep package_pulled`
- **A Go module is refused because of its host:** add the host to [go-hosts.conf](../deploy/package-mirror/go-hosts.conf), but only if outsiders cannot read its logs. Then restart the service.
- **Remove everything that it keeps:** remove the container and the volume `tada_package-mirror-data`.

`make mirror-test` checks it in about two minutes, with a mirror of its own, so the stack need not run. It needs the internet, because it uses the real registries. `SANDBOX_RUNTIME=runsc make mirror-test` does the same from sandboxes under gVisor.

### Sandboxes

`make sandbox-test` tests the isolated places in which agents will run, in about 3 minutes, with containers of its own. It needs the internet. It tries a fork bomb, a full disk and too much memory, always within limits that it has checked first. `SANDBOX_RUNTIME=runsc` uses [gVisor](#gvisor), and `SSH=1` a second Docker daemon over SSH, in a privileged container. Your own keys and SSH configuration are not used. How it works is in [internal/sandbox](../internal/sandbox/README.md).

`make kind-sandbox-test` runs the same test for sandboxes as pods, in about 6 minutes. It needs the cluster from `make kind-up`, and makes namespaces of its own whose names begin with `sbx-`. Pods never use gVisor there; [dev-parity.md](dev-parity.md#gvisor) says what that leaves open.

`make agentrun-test` runs agents in such sandboxes, with a scripted model and without the internet. It takes about 6 minutes, and `SANDBOX_RUNTIME=runsc` uses gVisor here too. What it checks is in [internal/agentrun](../internal/agentrun/README.md).

In the local stack, `orchestrator-worker` reaches Docker only through [`docker-proxy`](../internal/dockerproxy/README.md). Its sandboxes use Docker's normal runtime. For gVisor, start the stack with:

```bash
TADA_SANDBOX_RUNTIME=runsc TADA_SANDBOX_ALLOW_WITHOUT_GVISOR=false make dev-app-up
```

If a test is killed, its containers can stay. Their names start with `tada.t`, for example `tada.tk4slzs3o.runtime.sandbox`.

### Environments of repositories

`make environment-test` tests how the dependencies of a repository are installed and kept apart from the runs, in about 5 minutes, with containers and a package mirror of its own. It also lets the fake agent work in a snapshot. It needs the internet. `make environment NAME=go-stockroom` builds one snapshot and writes its report to [docs/readiness](readiness/). How it works is in [internal/environment](../internal/environment/README.md).

Snapshots are images with the name `tada-environment`, on top of `tada-toolchain`. Remove them when you need the space.

### Gates

`make gates-test` runs the gates on fixtures, with good fixes and with changes that try to cheat, in [two parts at once](../dev/README.md#suites-in-parts). It has a database, object storage and a package mirror of its own, and needs the internet. `RUN=TestNode` runs only one test, and `SANDBOX_RUNTIME=runsc` uses gVisor. How the gates work is in [internal/gates](../internal/gates/README.md).

### Telemetry

Telemetry is optional and off by default. To add it to the stack:

```bash
make dev-obs-up     # start core if needed, and the obs profile
make dev-obs-smoke  # send a trace, a metric and a log line, and find them in Grafana
```

| Service | Address | Login |
| --- | --- | --- |
| OpenTelemetry Collector | `localhost:4317` (OTLP gRPC), `http://localhost:4318` (OTLP HTTP) | none |
| Grafana | <http://localhost:3002> | none, you are admin |
| Prometheus | <http://localhost:9090> | none |
| Loki, API only | `http://localhost:3100` | none |

Services send everything to the collector; in containers its address is `otel-collector`. It passes traces to Tempo, metrics to Prometheus and logs to Loki, and all three are datasources in Grafana. In Grafana, a log line with a trace id links to its trace, and a span links to its logs. Tempo has no host port; use it through Grafana.

Prometheus, Loki and Tempo keep data for 7 days. `make dev-up` does not stop obs when it is running. To stop everything, use `make dev-down`.

The collector and Loki show no health status in `docker ps`, because their images have nothing to run a check with. Grafana's healthcheck covers them.

### Measurements

Reference machine, 2026-12-18:

| `make dev-up` | Time | Target |
| --- | --- | --- |
| Cold: no images, no data | 33 s | 2 min |
| No data, images present | 12 s | |
| Warm: after `make dev-down` | 8 s | 20 s |

`make dev-obs-up` takes 21 s after `make dev-down`, with the images present.

The images take about 1.4 GB, those of obs another 2.5 GB, and the time to download them depends on the connection.

| Service | Memory, idle |
| --- | --- |
| Postgres | 144 MiB |
| Forgejo github-standin | 107 MiB |
| Forgejo staging | 103 MiB |
| MinIO | 85 MiB |
| Temporal | 62 MiB |
| Temporal UI | 7 MiB |
| **Total** | **about 510 MiB** |

This is an empty stack shortly after starting, without tada's own services. Use under load will be higher.

With obs, measured one minute after `make dev-obs-up`:

| Service | Memory, idle |
| --- | --- |
| Grafana | 273 MiB |
| Tempo | 208 MiB |
| Loki | 60 MiB |
| OpenTelemetry Collector | 40 MiB |
| Prometheus | 36 MiB |
| **obs** | **about 620 MiB** |
| core, at the same moment | about 530 MiB |
| **Core and obs** | **about 1.15 GiB** |

While the collector received 1000 traces, metrics and log lines per second each for two minutes, the highest of four samples of the total was 1.5 GiB. The budget for core with obs is 12 GB.

## Run the Kubernetes cluster

Some behaviour exists only on Kubernetes: sandbox pods, network policies and the Helm charts. For that there is a local [kind](https://kind.sigs.k8s.io) cluster. It is separate from the compose stack and both can run at the same time.

```bash
make kind-up    # create the cluster, or update Cilium in an existing one
make kind-test  # check that a pod can only reach what a network policy allows
make kind-stop  # stop the cluster and keep its data
make kind-down  # delete the cluster and the registry, including pushed images
```

**Stop the cluster when you do not need it.** Kubernetes alone takes about half a core, also when nothing happens. Every target that needs the cluster starts it again, with its registries. After `make kind-up`, `make kind-deps`, `make kind-app`, `make kind-snapshots` and `make kind-dev` it stays on. The suites `kind-e2e`, `kind-policies`, `kind-test`, `kind-sandbox-test` and `kind-deps-check` stop it again if they had to start it, unless another suite still uses it ([power.sh](../dev/kind/power.sh)). A cluster that ran when the machine went down starts with Docker again; one that was stopped does not.

`make` installs kind, helm and kubectl at the versions pinned in `tools.mk` into `.tools/`. To use them by hand, run `source dev/bind-tools.sh`: it puts all pinned tools on the `PATH` of that shell only. The context is `kind-tada`, and `make kind-up` makes it the current one.

| Part | Details |
| --- | --- |
| Nodes | one control-plane, one worker for everything, one worker for sandboxes |
| Sandbox worker | label `tada/pool=sandbox` and taint `tada/pool=sandbox:NoSchedule`; a sandbox pod needs a `nodeSelector` and a toleration |
| Network | Cilium, also in place of kube-proxy, so that network policies are enforced; it encrypts between the nodes with WireGuard, which the kernel must have, as that of WSL2 does |
| Image registry | `localhost:5001`, the same name on the host and in pods: `docker push localhost:5001/api:dev` |
| Snapshot registry | `localhost:5002`, only with a login: `snapshot-reader` may read and `env-builder` also write. `make kind-app` puts the logins in Secrets |
| Ingress | `localhost:8088` and `localhost:8443` go to ports 80 and 443 of the control-plane node. No ingress controller is installed yet |

`make kind-test` needs an internet connection, because it first shows that an external address is reachable without a policy.

A change to `dev/kind/cluster.yaml` needs `make kind-down` and `make kind-up`. `make kind-down` leaves the downloaded images in Docker, such as `kindest/node`.

In WSL2, `cilium status` shows one degraded module, `socket-termination`, next to an otherwise healthy agent. The WSL2 kernel cannot close open connections to a Service's pod when that pod is deleted, so a client may hang on such a connection until its own timeout. Network policies are not affected.

Measured on the reference machine, 2026-12-18, with the compose core profile running:

| | Time | Target |
| --- | --- | --- |
| `make kind-up`, cold: tools installed, no images | 2 min 5 s | 6 min |
| `make kind-up`, kind and registry images present | 1 min 33 s | |
| `make kind-up`, cluster exists | 5 s | |

Installing the tools the first time took about one more minute. The idle cluster uses about 2.2 GiB of memory: 1.05 GiB for the control-plane and 0.55 to 0.6 GiB per worker.

### Backing services in the cluster

```bash
make kind-deps        # install or update them, and wait until they are ready
make kind-deps-check  # use every service from a pod in the cluster
make kind-policies    # check what a sandbox and each service can reach
```

This installs Postgres, Temporal, both Forgejos and MinIO in the namespace `tada`, from the Helm charts that production will use; see [deploy/helm/](../deploy/helm/README.md). Names, ports and credentials equal those of the compose stack, but the data is separate. `make dev-seed` only fills the Forgejos in compose; `make kind-app` fills those in the cluster.

Network policies deny every connection that is not on the [list](architecture/services.md#allowed-connections). **If a new service cannot connect, or only times out, its connection is missing there:** add it to `network.connections` in [tada-deps/values.yaml](../deploy/helm/tada-deps/values.yaml) and to the table, and run `make kind-deps`. To see what Cilium drops, use `cilium monitor --type drop` in its pod on the node.

Nothing is published on the host. To reach a service from there, forward a port that is free:

```bash
kubectl --context kind-tada --namespace tada port-forward service/temporal-ui 18233:8080
```

To delete the services with their data, run `kubectl --context kind-tada delete namespace tada tada-sandboxes`. `make kind-down` deletes them as well.

On the reference machine, 2026-12-18, the first `make kind-deps` took 49 s including the download of the images, and 26 s in an empty namespace with the images present. Repeating it takes 1 s. With the services running, the three nodes use about 3.8 GiB of memory together, as reported by `docker stats`.

### tada's own services in the cluster

```bash
make kind-app  # update the backing services, seed, migrate, build the image and install the chart; safe to repeat
```

This installs the chart [deploy/helm/tada](../deploy/helm/README.md) in the same namespace. Run it again after a change.

### Live update in the cluster

```bash
make kind-dev       # deploy the services and update them after every edit; Ctrl-C stops
make kind-dev-down  # delete what it deployed
```

This runs [Tilt](https://tilt.dev), which needs the cluster from `make kind-up`. The sample service then answers on <http://localhost:8085>, and Tilt shows logs and build errors on <http://localhost:10350>. An edit to `dev/sample/main.go` is live after about 1.2 s. [kind-inner-loop.md](research/kind-inner-loop.md) has the comparison with Skaffold and Make.

Tilt compiles on the host and copies the binary into the running pod. The pod uses a development image, `dev/live/kind.Dockerfile`, and not the image for production. When a service crashes, it stays down until the next edit.

To add a service, add a `go_service(...)` line to the `Tiltfile`, with a host port from `dev/doctor/ports.go`. While Tilt runs, `make doctor` warns about ports 8085 and 10350, because it only recognises tada's containers.

Keep the checkout on the Linux file system. Under `/mnt/c`, file change events may not arrive; this was not tried.

### gVisor

Production runs sandboxes under gVisor. In the shared kind cluster it is off: nothing installs it, and sandbox pods use the normal runtime (runc). `make kind-gvisor-test` tests them under gVisor, in a cluster of its own; see below.

The reason is WSL2. gVisor replaces the kernel interface that a container sees, and depends on details of the host kernel to do so. WSL2 has Microsoft's own kernel, and in kind gVisor would also run inside a node that is itself a container. Plan v3 calls this combination fragile, so a failing test would often say something about the laptop and not about tada. In kind it has not been tried.

This means that the shared kind cluster does not prove that a workload runs under gVisor, or that gVisor isolates it.

**`make kind-gvisor-test`** does, as far as one machine can. It makes the kind cluster `tada-gvisor` from [gvisor-cluster.yaml](../dev/kind/gvisor-cluster.yaml), copies `runsc`, `containerd-shim-runsc-v1` and `gvisor-bin` from `/opt/gvisor/20261214.0` into its node for sandboxes, and adds them to containerd there. It then runs the tests of `make kind-sandbox-test` with the handler `runsc`, and a run of OpenHands. At the end it deletes the cluster; `KEEP=1` keeps it. It takes about 15 minutes and 4 GB of memory more than the shared cluster, and needs gVisor installed for Docker as below; `GVISOR=<directory>` names another release. Nothing on the host changes, and the shared cluster is not touched. [dev-parity.md](dev-parity.md#gvisor) says what it proves.

**With plain Docker it works in WSL2**, as the trial in [gvisor.md](research/gvisor.md) showed. Install one release in its own directory, and add it as an extra runtime. The default stays runc, and a reload does not stop any container:

```bash
release=20261214.0 && cd "$(mktemp -d)" && curl -fsSLO "https://storage.googleapis.com/gvisor/releases/release/$release/x86_64/gvisor.tar.bz2" -O "https://storage.googleapis.com/gvisor/releases/release/$release/x86_64/gvisor.tar.bz2.sha512" && sha512sum -c gvisor.tar.bz2.sha512 && sudo mkdir -p "/opt/gvisor/$release" && sudo tar -xjf gvisor.tar.bz2 --no-same-owner -C "/opt/gvisor/$release"
```

Then add `"runsc": {"path": "/opt/gvisor/20261214.0/runsc"}` to `runtimes` in `/etc/docker/daemon.json`, and check it:

```bash
sudo systemctl reload docker && docker run --rm --runtime runsc alpine cat /proc/version
```

The answer must contain `gvisor`. To remove it, delete the line, reload Docker and delete `/opt/gvisor`.

## Troubleshooting

Start with `make doctor`, then `docker compose -f dev/compose/compose.yaml --profile '*' ps --all` and `make dev-logs SERVICE=<name>`.

| Symptom | Cause | Solution |
| --- | --- | --- |
| `permission denied while trying to connect to the docker API` | your user is not in the group `docker`, or the group is not active yet | `sudo usermod -aG docker "$USER"`, then log out and in; in WSL, run `wsl --shutdown` in PowerShell |
| `error getting credentials` with `docker-credential-desktop.exe` | `~/.docker/config.json` names the credential helper of Docker Desktop, which is not on the `PATH` | put it on the `PATH`, or remove the `credsStore` line if you do not use Docker Desktop |
| `port is already allocated` or `address already in use` | another program uses the port | `make doctor` names the port and the service that needs it. In WSL2 it can also be a Windows program, which `make doctor` may not see |
| A second cluster does not start, or `make sandbox-test` finds "exited" instead of "out of memory" | the limit on inotify instances, 128 per user by default and shared by all containers. One kind cluster takes most of them; the services in compose take none | stop the cluster, or `sudo sysctl fs.inotify.max_user_instances=512`; to keep it, put the setting in a file in `/etc/sysctl.d/` |
| The end-to-end test says `the repository is not seeded`, or Forgejo answers 401 | the data was deleted or the tokens in `dev/.env.forgejo` are old | `make dev-e2e`, which seeds again; if that does not help, start from the beginning as below |
| A kind target says `the cluster does not answer` | the cluster did not survive a restart of Docker or WSL | `make kind-down`, then `make kind-up` and `make kind-deps` |
| The disk is full, or a check says that too little space is left | build caches, old images and volumes | `make disk-clean`, see [Keep the disk from filling up](#keep-the-disk-from-filling-up). If that is not enough, `docker system df` shows what Docker uses. On WSL2, look at what else fills `C:` |

To start from the beginning, `make dev-reset` deletes all data of the compose stack after asking, and `make kind-down` deletes the cluster.

## Reference machine

Output on the development machine (WSL2, Docker Engine inside Debian 13, no `.wslconfig` found) on 2026-12-18:

```text
Environment: WSL2

ok    Docker daemon         29.9.2
ok    Docker Compose        5.6
ok    kubectl               not on the PATH; make uses its own copy
ok    kind                  not on the PATH; make uses its own copy
ok    helm                  not on the PATH; make uses its own copy
ok    memory for Docker     16.7 GB
ok    CPUs for Docker       16
ok    free disk             848 GB (/var/lib/docker)
ok    free disk on Windows  226 GB (C:)
ok    ports                 all 26 available

0 failed, 0 warnings. The core profile can run.
```

### Memory budget

Plan v3 section 19 asks: is 8 GB (core) / 12 GB (with obs and kind) available to Docker under WSL2?

**Yes.** Docker can use 16.7 GB on this machine without any `.wslconfig` change. That memory is shared with everything else running in WSL, such as editors and Go builds, so about 4.7 GB is left for those when the stack uses the full 12 GB. The backing services stay far below that: about 0.5 GB for core and 1.2 GB with obs when idle (see [Measurements](#measurements)). The kind cluster adds about 2.2 GB when idle (see [Kubernetes](#run-the-kubernetes-cluster)). tada's own services are not measured yet.

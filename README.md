# tada

Think, Architect, Develop, Assure\
The Agentic Development Automat

An agentic software-delivery platform: agents work on tasks in sandboxes, verification gates check their output, and changes are promoted through a two-tier git model. The design is in [plans/01-platform-plan-v3.md](plans/01-platform-plan-v3.md). Diagrams of the current architecture are in [docs/architecture/](docs/architecture/README.md). What can attack it, and what must stop that, is in [docs/threat-model.md](docs/threat-model.md).

## Repository layout

| Path | Purpose |
| --- | --- |
| `cmd/` | One directory per binary (`api`, `forwarder`, `model-gateway`, `orchestrator-worker` and the `tada` CLI today) |
| `internal/` | Go packages shared by the binaries |
| `proto/` | buf-managed API and runner protocol definitions |
| `db/` | Postgres schema migrations and sqlc queries |
| `web/` | React + TypeScript operator UI |
| `definitions/` | Schemas and example agent, pipeline and gate definitions |
| `images/` | Sandbox and env-builder container images |
| `deploy/` | Helm charts, values files and infrastructure code |
| `evals/` | Evaluation suites and golden tasks |
| `dev/` | Local development environment (compose, kind, seed data, fakes) |
| `docs/architecture/` | Diagrams of the current architecture, and how to keep them current |
| `docs/adr/` | Architecture decision records |
| `docs/runbooks/` | What a person does when something is broken |
| `plans/` | Design documents (see below) |
| `backlog/` | Task tracking with Backlog.md (see below) |

Each directory has its own README describing what belongs there.

## Building

Requires Go (version in `go.mod`), GNU Make and Docker; [docs/dev-setup.md](docs/dev-setup.md#prerequisites) has the full list.

```bash
make help    # list targets
make doctor  # check that this machine can run the local stack
make dev-up  # start the local stack
make dev-obs-up  # the same, with telemetry in Grafana
make dev-seed  # fill its Forgejos with users, tokens and repositories
make dev-e2e  # run the end-to-end test against the local stack
make kind-up  # create the local Kubernetes cluster
make build   # build binaries into bin/
make test    # run unit tests
make fixtures-check  # check the fixture repositories in dev/fixtures
```

Setting up a machine is described in [docs/dev-setup.md](docs/dev-setup.md). What a passing local test does not prove is in [docs/dev-parity.md](docs/dev-parity.md); read it before you rely on one.

`make generate` regenerates the code in `internal/gen/` and the [diagram of the database](docs/architecture/schema.md) after a change in `proto/` or `db/`; commit the result. It needs Docker, for a throwaway Postgres. It installs the tools it needs, at the versions pinned in `tools.mk`, into `.tools/` of the main checkout. Running migrations is described in [db/migrations/README.md](db/migrations/README.md).

## CI

GitHub Actions runs [.github/workflows/ci.yml](.github/workflows/ci.yml) on every pull request. It is one short job, `check`, to keep it quick:

| Step | Fails when |
| --- | --- |
| `make secrets` | gitleaks finds a secret anywhere in the git history, in every fetched branch. A proven false positive goes in [.gitleaksignore](.gitleaksignore), with the reason |
| `make test` | a unit test fails, a package does not compile, an image has no digest, or a workflow no longer replays a recorded history. Skipped when only `docs/`, `backlog/`, `plans/` or Markdown files changed |

**Run the other checks yourself before you push.** CI does not run them:

```bash
make generate-check lint helm-lint supply-chain-due
```

| Check | Fails when |
| --- | --- |
| `make generate-check` | `internal/gen/` or the diagram of the database does not match `proto/` and `db/` |
| `make migrations-test` | a migration does not run up and down on an empty and a filled database, or a rule of the schema is missing. Only needed when `db/` changed |
| `make credentials-test` | the credentials of a run reach another run or outlive their own, or the commands to [change the signing key](docs/runbooks/change-run-token-key.md) do not work. Only needed when `internal/runcreds/`, `internal/runtoken/`, `dev/seed/` or the version of Forgejo changed. Needs Docker |
| `make staging-test` | staging and product get out of step, or the commands in the [repair procedure](docs/runbooks/repair-staging.md) do not work. Only needed when `internal/stagingsync/`, the procedure, `dev/seed/` or the version of Forgejo changed. Needs Docker |
| `make sandbox-test` | a sandbox reaches what it must not, a limit does not hold, or something is left after a crash. Only needed when `internal/sandbox/`, `internal/dockerproxy/` or `internal/forwarder/` changed; run it with `SANDBOX_RUNTIME=runsc` and with `SANDBOX_PROXY=1` too. Needs Docker |
| `make agentrun-test` | an agent breaks the contract: it starts twice, loses events, follows files of the branch or cannot be stopped. Only needed when `internal/agentrun/`, `internal/agentrunner/`, `internal/executor/`, `internal/modelgateway/` or `images/agent/` changed; run it with `SANDBOX_RUNTIME=runsc` too. Needs Docker and about 4 GB of images |
| `make bugfix-test` | a run does not survive a killed worker, a malicious issue gets a secret out, or failed gates do not go back to the agent. Only needed when `internal/bugfix/`, or what it calls, changed. Needs Docker and about 20 minutes; `RUN=TestStart` is one test |
| `make lint` | golangci-lint reports a problem, or a Go file is not formatted |
| `make helm-lint` | a Helm chart does not render |
| `make supply-chain-due` | nobody did the weekly round of scan and updates for 14 days; see [docs/supply-chain.md](docs/supply-chain.md) |
| `make scan` | a Go module or an image of the pilot has a vulnerability to act on. Only needed when a dependency changed |
| `make diagrams-check` | a Mermaid diagram in `docs/` does not render. Only needed when a diagram changed |

**The end-to-end tests do not run by themselves.** Run them once before you merge a change to the local stack, the charts or the services, on the final commit with `main` merged in, and again only when one of these changes after that. Run them locally with `make dev-e2e` and `make kind-e2e`, or on GitHub, from a clean checkout:

```bash
gh workflow run e2e.yml --ref <branch>
```

Nothing runs on `main` after a merge, so bring a branch up to date with `main` before you merge it.

**GitHub protects `main`** with the ruleset of [ADR-0016](docs/adr/0016-protected-paths-and-dogfooding-rules.md#enforcement-on-github): a pull request, the check `check`, no force push and no deletion. An approval and signed commits are off since 2026-12-19, and must be on again before anybody or anything else gets write access. The owner can bypass the rules, so for the owner a failed check is only a warning. CI of a pull request from an outside contributor starts after the owner approves it.

A secret that was committed stays in the history after it is deleted from the files: revoke it first, then clean the branch.

## plans/

The design documents that tada is built from. `01-platform-plan-v3.md` is the current plan; v1 and v2 are kept for history because v3 refers back to them. `02-landscape-review.md` and `03-adversarial-review.md` are the reviews that shaped v3. Decisions are recorded as ADRs in [docs/adr/](docs/adr/README.md). An accepted ADR that changes the plan must be reflected in a new plan version or a dated note in the plan; routine implementation progress is tracked in `backlog/`, not in the plans.

## backlog/

Work is tracked with [Backlog.md](https://github.com/MrLesk/Backlog.md). Tasks, milestones and decisions live as markdown files under `backlog/`, but they are changed only through the `backlog` CLI, never by hand. Phase 0 is milestone `m-0` with epic `TASK-1`, and phase 1 is `m-1` with `TASK-12`.

```bash
backlog task list --plain
backlog task view TASK-1 --plain
```

Backlog config decisions (reviewed once the repo existed, in TASK-1.1):

- `auto_commit: false`: task changes are committed together with the code they describe, so one commit shows both the work and the task status that goes with it.
- `check_active_branches: false`: there is one developer working on `main`, so there are no other branches whose task state needs merging. Revisit this when work runs in parallel on several branches or worktrees, because then task IDs and statuses can diverge between branches.

## Licence

No licence has been chosen yet, so all rights are reserved. Parts made by others keep their own licences; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

Report a vulnerability as described in [SECURITY.md](SECURITY.md).

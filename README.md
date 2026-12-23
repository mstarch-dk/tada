# tada

Think, Architect, Develop, Assure\
The Agentic Development Automat

An agentic software-delivery platform: agents work on tasks in sandboxes, verification gates check their output, and changes are promoted through a two-tier git model. The design is in [plans/01-platform-plan-v3.md](plans/01-platform-plan-v3.md). Diagrams of the current architecture are in [docs/architecture/](docs/architecture/README.md). What can attack it, and what must stop that, is in [docs/threat-model.md](docs/threat-model.md).

[![The platform of tada: two servers, their services and connections](docs/architecture/platform.svg)](docs/architecture/overview.md)

Two more posters, about the security and about what this repository contains, are in the [overview](docs/architecture/overview.md).

## Repository layout

| Path | Purpose |
| --- | --- |
| `cmd/` | One directory per binary (`api`, `forwarder`, `model-gateway`, `orchestrator-worker` and the `tada` CLI today) |
| `internal/` | Go packages shared by the binaries |
| `proto/` | buf-managed API and runner protocol definitions |
| `db/` | Postgres schema migrations and sqlc queries |
| `web/` | The pages for people: runs, evidence and approval. React and TypeScript |
| `definitions/` | Schemas and example agent, pipeline and gate definitions |
| `images/` | Sandbox and env-builder container images |
| `deploy/` | Helm charts, values files and infrastructure code |
| `evals/` | Evaluation suites and golden tasks |
| `dev/` | Local development environment (compose, kind, seed data, fakes) |
| `docs/architecture/` | Diagrams of the current architecture, and how to keep them current |
| `docs/assistants.md` | How an assistant such as Claude Code uses the backlog for you, without your session |
| `docs/user-stories.md` | What a user wants from tada, how the work flows, and what is missing |
| `docs/capabilities/` | What tada does well and badly today, scored on twelve axes, and what would raise each score |
| `docs/adr/` | Architecture decision records |
| `docs/limits/` | All limits of tada, which one counts on a path, and how to find the one behind an error |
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
make check   # before a push: everything that your branch needs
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

**Run the other checks yourself before you push.** CI does not run them. Commit first, and merge `main`:

```bash
make check                  # the quick checks, then the slow ones that your branch requires
make check-plan             # only show which slow ones are required or recommended, and why
make check WITH=dev-e2e     # run a recommended one too; WITH=all runs all of them
make check-times            # how long the checks took, by Backlog task, check and test
```

The quick checks are `test`, `generate-check`, `lint`, `helm-lint`, `supply-chain-due` and `secrets`, and `diagrams-check` when a document with a diagram changed. The rules for the slow ones are in [dev/affected/rules.go](dev/affected/rules.go). A change of the code that a slow check tests makes it required. A change of a shared file, such as `go.mod`, `deploy/Dockerfile`, `images/` or a variable of the `Makefile`, only recommends it, and you decide from the meaning and risk of the change. In the `Makefile`, a changed target counts only for the checks whose target uses it. Network policies, sandbox isolation, credentials, protected paths, approvals and the release check are always required. A check that passed is not repeated until something that it tests changes. After a merge of `main`, that is only when both your branch and the merge touch it.

| Check | Fails when |
| --- | --- |
| `make generate-check` | `internal/gen/` or the diagram of the database does not match `proto/` and `db/` |
| `make migrations-test` | a migration does not run up and down on an empty and a filled database, a rule of the schema is missing, or a role of the database may do more or less than it should |
| `make audit-test` | the copy of the audit log misses an event, can be deleted, or does not show that the database was changed. Needs Docker |
| `make recorded-data-test` | expired data of a run is not deleted, a service can delete it too early, or somebody reads a transcript without an entry in the audit log. Needs Docker |
| `make artifacts-test` | a step reads an artifact that its definition does not name or that belongs to another run, or an artifact can be changed. Needs Docker |
| `make credentials-test` | the credentials of a run reach another run or outlive their own, or the commands to [change the signing key](docs/runbooks/change-run-token-key.md) do not work. Needs Docker |
| `make definitions-test` | a version of the definitions gets into Postgres without the owner's signature or a merge, or changes there unnoticed. Needs Docker |
| `make staging-test` | staging and product get out of step, or the commands in the [repair procedure](docs/runbooks/repair-staging.md) do not work. Needs Docker |
| `make sandbox-test` | a sandbox reaches what it must not, a limit does not hold, or something is left after a crash. Run it with `SANDBOX_RUNTIME=runsc` and with `SANDBOX_PROXY=1` too. Needs Docker |
| `make agentrun-test` | an agent breaks the contract: it starts twice, loses events, follows files of the branch or cannot be stopped. Run it with `SANDBOX_RUNTIME=runsc` too. Needs Docker and about 4 GB of images |
| `make bugfix-test` | a malicious issue gets a secret out, failed gates do not go back to the agent, or a stop or limit leaves something running. Needs Docker and about 7 minutes; `RUN=TestStart` is one test |
| `make kill-test` | a run does not survive a worker that is killed during or after a step. **By hand:** `make check` only recommends it, so run it after a change of [how a run recovers](dev/bugfix/README.md#kill-test). Needs Docker and about 15 minutes; `RUN=TestKill/Commit` is one step |
| `make lint` | golangci-lint reports a problem, or a Go file is not formatted |
| `make helm-lint` | a Helm chart does not render |
| `make supply-chain-due` | nobody did the weekly round of scan and updates for 14 days; see [docs/supply-chain.md](docs/supply-chain.md) |
| `make scan` | a Go module or an image of the pilot has a vulnerability to act on |
| `make diagrams-check` | a Mermaid diagram in `docs/` does not render |

| `make dev-e2e` | the services do not work together in the local stack, an agent can change a protected path, or a secret of a run is in what tada records |
| `make kind-e2e` | the same in Kubernetes, or a network policy lets through too much. Only for a change of the charts, the image, the migrations or how a service starts |

**The selection can miss something:** two changes that only fail together, or a rule that is wrong. `make e2e-full` runs both end-to-end suites completely, about 2 to 3 minutes. Run it on `main` now and then. Nothing starts it for you, but `make check` reminds you when the last one is more than a day old and `main` has changed since. The reminder names the merges since then that skipped a recommended check, as far as the runs recorded on this machine show. From a clean checkout, the suites also run on GitHub:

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

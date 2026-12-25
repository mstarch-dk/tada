# tada (Think, Architect, Develop, Assure)

The Agentic Development Automat

An agentic software-delivery platform: you describe work, agents do it in sandboxes, gates check the result, and a person decides about it before it reaches your product. [What tada is](docs/introduction.md) explains it on one page.

## Status

tada is in early development. There is no release and no hosted service, and things change without notice. [What works today](docs/introduction.md#what-works-today) also says what is missing, and the [changelog](CHANGELOG.md) lists what users notice.

## Documentation

Read it as a site, with a search: **<https://mstarch-dk.github.io/tada/>**. Or here:

| You want to | Read |
| --- | --- |
| Have software built with tada | [Contents for users](docs/guide/README.md) |
| Run tada for others: servers, access, repositories, alerts | [Contents for administrators](docs/admin/README.md) |
| Change tada itself | [Contents for developers](docs/developers.md), and below |
| Know what can attack it, and what stops that | [Threat model](docs/threat-model.md) |
| Look something up | [All documentation](docs/README.md), [glossary](docs/glossary.md) |

[![The platform of tada: two servers, their services and connections](docs/architecture/platform.svg)](docs/architecture/overview.md)

More posters, about the way of the work, the security and what this repository contains, are in the [overview](docs/architecture/overview.md).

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
| `docs/guide/`, `docs/admin/` | Contents for users and for administrators |
| `docs/architecture/` | Diagrams of the current architecture, and how to keep them current |
| `docs/assistants.md` | How an assistant such as Claude Code uses the backlog for you, without your session |
| `docs/user-stories.md` | What a user wants from tada, how the work flows, and what is missing |
| `docs/capabilities/` | What tada does well and badly today, scored on twelve axes, and what would raise each score |
| `docs/checks.md` | Which checks run for a change, and what each one finds |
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

## Before you push

CI runs only the secret scan and the unit tests. Run the rest yourself, after a commit and a merge of `main`:

```bash
make check
```

What it runs, what each check finds, and how `main` is protected is in [docs/checks.md](docs/checks.md).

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

## Contributing and support

Pull requests, bug reports and ideas are welcome: [CONTRIBUTING.md](CONTRIBUTING.md) says how, and the [code of conduct](CODE_OF_CONDUCT.md) applies. [SUPPORT.md](SUPPORT.md) says where to ask. Report a vulnerability in private, as described in [SECURITY.md](SECURITY.md).

## Licence

Copyright 2026 Martin Starch. tada is source-available under the [Functional Source License 1.1 with Apache 2.0 as future licence](LICENSE.md) (`FSL-1.1-ALv2`). In short:

- **You may** use, change and share it for any purpose except the next one, also inside a company.
- **You may not** offer it to others in a commercial product or service that competes with it.
- **After two years,** each version is also available under the Apache License 2.0.

Only the text of the licence counts, not this summary. Parts made by others keep their own licences; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

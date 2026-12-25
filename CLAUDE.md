
<!-- BACKLOG.MD GUIDELINES START -->
<!-- backlog.md-instructions-version: 2.0.0 -->
## Backlog.md

This project uses Backlog.md for tasks (plans, acceptance criteria, Q&A), drafts, milestones, docs and project decisions.

- `backlog agent-instructions` — Start here for Backlog work.
- `backlog <command> --help` — Commands and options (record changes via CLI only).
<!-- BACKLOG.MD GUIDELINES END -->

## Naming Backlog tasks

When you refer to a Backlog task in a message to the user, in a pull request or in documentation, write its number and a brief title in square brackets, for example "12.8 [Environment per repository]". A number alone says nothing to the reader. Shorten the title to a few words.

## Before you open a pull request

Read [claude-docs/pull-requests.md](claude-docs/pull-requests.md) before you open a pull request or push more changes to one, and follow it.

## Documentation

[docs/README.md](docs/README.md) leads users, administrators and developers to a contents page each. When you change a command, a page, a role, an alert, a runbook or a step that a person does, update what describes it for its readers in the same change. A new file in `docs/`, and a new `README.md` elsewhere, needs a link from a contents page, and a new runbook one from [docs/admin/README.md](docs/admin/README.md). "Operator" is the role in tada; who looks after the servers is the "server administrator".

## Architecture diagrams

[docs/architecture/](docs/architecture/README.md) shows the current architecture. When you change a service, a data store, a pipeline step, a gate, the agent runtime, promotion, a server or an external system, update the matching diagram in the same change. Its README says which file belongs to which change. The posters in [overview.md](docs/architecture/overview.md) are part of this.

In overview documentation, write the full name "tada (Think, Architect, Develop, Assure)" at the first mention.

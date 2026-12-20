
<!-- BACKLOG.MD GUIDELINES START -->
<!-- backlog.md-instructions-version: 1.55.3 -->
<CRITICAL_INSTRUCTION>

## Backlog.md Workflow

This project uses Backlog.md for task and project management.

**At the beginning of each conversation in this project, run `backlog instructions overview` before answering or taking action. Re-read it only if you have not read it yet in the current conversation.**

Use the overview to decide whether to search, read, create, or update Backlog tasks.

Before task lifecycle actions, read the matching detailed guide:
- `backlog instructions task-creation` before creating or splitting tasks
- `backlog instructions task-execution` before planning, changing status or assignee, adding a plan or implementation notes, or implementing task work
- `backlog instructions task-finalization` before checking acceptance criteria, writing final summaries, or moving tasks to terminal statuses

Use `backlog <command> --help` before running unfamiliar commands. Help shows options, fields, and examples.

Do not edit Backlog task, draft, document, decision, or milestone markdown files directly. Use the `backlog` CLI so metadata, relationships, and history stay consistent.

</CRITICAL_INSTRUCTION>
<!-- BACKLOG.MD GUIDELINES END -->

## Naming Backlog tasks

When you refer to a Backlog task in a message to the user, in a pull request or in documentation, write its number and a brief title in square brackets, for example "12.8 [Environment per repository]". A number alone says nothing to the reader. Shorten the title to a few words.

## Before you open a pull request

CI runs only the secret scan and the unit tests. Run the checks locally, on the committed state of the branch, before you open a pull request and before you push more commits to one:

```bash
make test generate-check lint helm-lint supply-chain-due
```

- All of them must pass. Fix a failure first; if you cannot, ask the user before you open the pull request.
- When a Mermaid diagram changed, also run `make diagrams-check`, even if only documents changed.
- Skip the others only when nothing but `docs/`, `backlog/`, `plans/` or Markdown files changed.
- When a dependency changed (an image, a Go module or a tool), also run `make scan`. [docs/supply-chain.md](docs/supply-chain.md) says what else to test. Write images as `name:tag@sha256:digest`.
- When the local stack, the charts or the services changed, also run `make dev-e2e` and `make kind-e2e`, once: on the final commit, with `main` merged in. While you work, run the cheaper tests of what you change.
- Repeat those two only when a later commit, or a later merge of `main`, changes the local stack, the charts or the services again. Otherwise the earlier result stands; name its commit in the pull request.
- Worktrees share one compose stack and one kind cluster. The make targets wait for each other, up to 30 minutes, so run the end-to-end tests in the background, and do not ask other sessions whether the stack is free.
- Say in the pull request description which checks you ran and their results.
- Do not start `e2e.yml` on GitHub or add CI jobs unless the user asks.

## Architecture diagrams

[docs/architecture/](docs/architecture/README.md) shows the current architecture. When you change a service, a data store, a pipeline step, a gate, the agent runtime, promotion, a server or an external system, update the matching diagram in the same change. Its README says which file belongs to which change.

In overview documentation, write the full name "tada (Think, Architect, Develop, Assure)" at the first mention.

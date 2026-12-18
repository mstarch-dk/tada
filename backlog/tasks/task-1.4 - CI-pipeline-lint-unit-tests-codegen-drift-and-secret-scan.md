---
id: TASK-1.4
title: 'CI pipeline: lint, unit tests, codegen drift and secret scan'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T08:23:00Z'
labels:
  - ci
milestone: m-0
dependencies:
  - TASK-1.1
  - TASK-1.3
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: medium
type: chore
ordinal: 5000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Without CI from the first commit, the gates the platform will enforce on agents are not enforced on its own code. CI runs on GitHub Actions unless an ADR decides otherwise.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Workflow runs on every pull request and on main: golangci-lint, go test ./..., make generate followed by a git diff check, and gitleaks
- [ ] #2 Each check is shown to fail on a deliberately bad change (documented in the pull request that introduces the workflow)
- [ ] #3 Median run time is under 5 minutes with caching
- [ ] #4 Required status checks are named in the README and enabled as branch protection on main
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Pin golangci-lint and gitleaks in tools.mk; add make targets lint, generate-check and secrets, so CI and local runs use the same commands and versions.
2. Add .golangci.yml (v2 format).
3. Add .github/workflows/ci.yml: four jobs (lint, test, generate, secrets) on pull_request and push to main; read-only token, actions pinned by commit SHA, .tools cached on tools.mk and go.mod.
4. Run each target locally, on the clean tree and on a deliberately bad change.
5. Name the required checks in the README.
6. Needs a GitHub repository (none exists yet; ask the user): push, open the PR, show each check failing there, measure run times, enable branch protection on main.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Workflow, lint config, make targets and README section are written; nothing has run on GitHub yet because the repo has no remote.
Local verification: lint, test, generate-check and secrets all pass on the current tree; actionlint v1.7.12 passes on the workflow. In throwaway clones, an unchecked error, a failing test, a query without regenerated code and a fake GitHub token each failed only their own check. A query file whose generated file is untracked also fails generate-check (git diff alone would miss it, so the target uses git status).
Remaining: create the GitHub repo, push main, open the PR, repeat the bad changes there (AC 1, 2), measure run times (AC 3), enable branch protection with checks lint, test, generate, secrets (AC 4). Branch protection on a private repo needs a paid GitHub plan; the account's plan could not be read with the current token.

Deferred 2026-12-18: private repo mstarch-dk/tada created (still empty) and set as origin; work committed on local branch task-1.4-ci. Push is blocked until the passphrase-protected GitHub SSH key is loaded at the machine: SSH_AUTH_SOCK=~/.ssh/agent.sock ssh-add ~/.ssh/id_ed25519_github. The gh token cannot replace it (no workflow scope). Then resume: push main and the branch, open the PR, and prove AC 1-4 there.
<!-- SECTION:NOTES:END -->

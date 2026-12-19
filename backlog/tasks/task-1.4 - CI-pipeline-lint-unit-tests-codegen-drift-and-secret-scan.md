---
id: TASK-1.4
title: 'CI pipeline: lint, unit tests, codegen drift and secret scan'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-19T20:40:00Z'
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
- [x] #1 Workflow runs on every pull request and on main: golangci-lint, go test ./..., make generate followed by a git diff check, and gitleaks
- [x] #2 Each check is shown to fail on a deliberately bad change (documented in the pull request that introduces the workflow)
- [x] #3 Median run time is under 5 minutes with caching
- [x] #4 Required status checks are named in the README and enabled as branch protection on main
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

Deferred 2026-12-18: private repo mstarch-dk/tada created (still empty) and set as origin; work committed on local branch task-1.4-ci. Push is blocked until the passphrase-protected GitHub SSH key is loaded at the machine. The gh token cannot replace it (no workflow scope). Then resume: push main and the branch, open the PR, and prove AC 1-4 there.

Resumed 2026-12-18. The commits were rewritten to the GitHub noreply address, because GitHub blocked the push, and main was pushed. The workflow arrived through https://github.com/mstarch-dk/tada/pull/1, whose comment documents each check failing on a bad change (https://github.com/mstarch-dk/tada/actions/runs/50319535783).
The four checks took 4 min 58 s with empty caches and 30 s with caches; in a later run with more code 78 s.
Blocked: branch protection (AC 4). GitHub answers 403, "Upgrade to GitHub Pro or make this repository public". The names are in the README, which says that they are not enforced yet.

AC 3 is met for the four checks of this task: they run in parallel and the slowest took 30 to 88 s with caches, in three runs. The whole workflow takes about 9.5 min with caches, because of e2e-kind from TASK-1.13.

2026-12-18, owner's decision: CI is reduced for now, to save minutes on the free GitHub plan. One job (check) on pull requests runs secrets, generate-check, test, lint and helm-lint; nothing runs on main, so AC 1 no longer holds in full. The end-to-end jobs of TASK-1.13 moved to e2e.yml, which starts by hand. Before: 21 to 26 billed minutes per run, on the pull request and again on main.

2026-12-18, owner's decision: CI is cut further, to as few minutes as possible. The check job runs only secrets, and test unless only documents changed. generate-check, lint and helm-lint run locally before a push. Reason: without runs on main no tool cache is shared between pull requests, so building the tools took the first run (https://github.com/mstarch-dk/tada/actions/runs/50339491559) to 10 minutes.

2026-12-19: tada is public, and a ruleset on main requires the check named check from GitHub Actions (TASK-7). The README names it. The owner can bypass it, as ADR-0016 decided.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
CI runs on every pull request, and the ruleset on main requires its check. Each check was shown to fail on a bad change in https://github.com/mstarch-dk/tada/pull/1, and a run takes about a minute. Criterion 1 was met when it was checked, but no longer holds in full, by the owner's decision of 2026-12-18 to save minutes: CI runs the secret scan and the unit tests, and nothing runs on main. generate-check, lint and helm-lint run locally before each pull request (CLAUDE.md); the end-to-end tests are in e2e.yml and start by hand. The exit review still needs them green on GitHub (TASK-1.28, criterion 3).
<!-- SECTION:FINAL_SUMMARY:END -->

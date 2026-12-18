---
id: TASK-1.1
title: Initialise git repo and monorepo skeleton
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T07:23:00Z'
labels:
  - repo
milestone: m-0
dependencies: []
references:
  - plans/01-platform-plan.md
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: chore
ordinal: 2000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Only plans/ and backlog/ exist today, and the directory is not a git repository. Every later task needs a repo with a fixed layout and conventions, so the layout is decided once here instead of drifting task by task. Layout source: plans/01-platform-plan.md section 11 plus the v2 additions (environments, mergequeue, steering, outcomes, dev/).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 git repository initialised; first commit contains plans/ and backlog/
- [x] #2 Directories cmd/, internal/, proto/, db/migrations/, web/, definitions/, images/, deploy/, evals/, dev/ and docs/adr/ exist, each with a README.md stating its purpose
- [x] #3 go.mod exists at the module root and go build ./... passes with a trivial main in cmd/tada
- [x] #4 Makefile has a help target that lists every documented target
- [x] #5 .gitignore and .editorconfig exist; secrets files (dev/.env*, *.pem, *.key) are ignored
- [x] #6 Top-level README explains the repo layout and how plans/ and backlog/ are used
- [x] #7 Backlog.md config reviewed now that git exists; the auto_commit and check_active_branches decision is recorded in the README
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. git init done in the initial commit (plans/ and backlog/ included).
2. Create cmd/, internal/, proto/, db/migrations/, web/, definitions/, images/, deploy/, evals/, dev/, docs/adr/, each with a README.md stating its purpose (layout from plan v1 section 11, v2 section 12, v3 services list). Only cmd/tada gets code now; other binaries arrive with their tasks.
3. go.mod at root plus a trivial cmd/tada/main.go. Go is not installed on this machine, so verify go build ./... in the official golang Docker image; installing Go locally is left to make doctor (TASK-1.5).
4. Makefile with self-documenting help (## comments) and build, test, vet, fmt, tidy, clean targets.
5. .gitignore (secrets: dev/.env*, *.pem, *.key; build output; backlog/.locks) and .editorconfig.
6. Top-level README: layout, how plans/ and backlog/ are used, Backlog config decision (auto_commit false, check_active_branches false, with reasons).
7. Verify each AC, finalize, commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Go is not installed on this machine; verified in golang:1 (go1.27.5) Docker image: go build ./..., go vet ./..., gofmt -l (clean), make build, ./bin/tada prints version. Docker pulls need DOCKER_CONFIG pointing at an empty config because docker-credential-desktop.exe is missing in WSL. Module path is plain 'tada' until the GitHub home is decided. go build ./... drops a root 'tada' binary, so /tada is gitignored. dev/.env.example is deliberately not ignored.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added the monorepo skeleton: 11 top-level directories each with a README stating purpose, go.mod (module tada, go 1.27) with a trivial cmd/tada main, a self-documenting Makefile (help, build, test, vet, fmt, tidy, clean), .gitignore covering secrets (dev/.env*, *.pem, *.key) and build output, .editorconfig, and a top-level README covering layout, plans/, backlog/ and the Backlog config decision (auto_commit and check_active_branches both stay false, with reasons). Verified build/vet/fmt in the golang Docker image and ignore rules with git check-ignore. Follow-ups: Go is not installed locally (make doctor, TASK-1.5, should catch this); module path may change once the GitHub org is known.
<!-- SECTION:FINAL_SUMMARY:END -->

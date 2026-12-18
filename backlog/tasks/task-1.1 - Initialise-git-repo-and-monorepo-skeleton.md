---
id: TASK-1.1
title: Initialise git repo and monorepo skeleton
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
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
- [ ] #1 git repository initialised; first commit contains plans/ and backlog/
- [ ] #2 Directories cmd/, internal/, proto/, db/migrations/, web/, definitions/, images/, deploy/, evals/, dev/ and docs/adr/ exist, each with a README.md stating its purpose
- [ ] #3 go.mod exists at the module root and go build ./... passes with a trivial main in cmd/tada
- [ ] #4 Makefile has a help target that lists every documented target
- [ ] #5 .gitignore and .editorconfig exist; secrets files (dev/.env*, *.pem, *.key) are ignored
- [ ] #6 Top-level README explains the repo layout and how plans/ and backlog/ are used
- [ ] #7 Backlog.md config reviewed now that git exists; the auto_commit and check_active_branches decision is recorded in the README
<!-- AC:END -->

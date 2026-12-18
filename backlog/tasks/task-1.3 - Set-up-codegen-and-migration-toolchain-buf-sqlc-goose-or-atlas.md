---
id: TASK-1.3
title: Set up codegen and migration toolchain (buf, sqlc, goose or atlas)
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - repo
  - tooling
milestone: m-0
dependencies:
  - TASK-1.1
  - TASK-1.2
parent_task_id: TASK-1
priority: medium
type: chore
ordinal: 4000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The API (Connect-RPC) and the data model are generated from schemas, so the generators and migration flow must work and be pinned before the first real schema is written in phase 1. goose and atlas both fit; the choice is made here and recorded.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Tool versions are pinned (for example in a tools file or .tool-versions) and make tools installs them reproducibly
- [ ] #2 buf lint and buf generate work on a placeholder proto and produce Go code under a generated directory
- [ ] #3 sqlc generates typed Go from db/migrations plus one sample query
- [ ] #4 The migration tool (goose or atlas) is chosen; rationale is recorded as a short ADR
- [ ] #5 A first migration enabling the pgvector extension applies and rolls back cleanly against the dev Postgres from the compose stack
- [ ] #6 make generate is idempotent: running it twice leaves no git diff
<!-- AC:END -->

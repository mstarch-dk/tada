---
id: TASK-1.3
title: Set up codegen and migration toolchain (buf, sqlc, goose or atlas)
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T08:10:00Z'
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
- [x] #1 Tool versions are pinned (for example in a tools file or .tool-versions) and make tools installs them reproducibly
- [x] #2 buf lint and buf generate work on a placeholder proto and produce Go code under a generated directory
- [x] #3 sqlc generates typed Go from db/migrations plus one sample query
- [x] #4 The migration tool (goose or atlas) is chosen; rationale is recorded as a short ADR
- [x] #5 A first migration enabling the pgvector extension applies and rolls back cleanly against the dev Postgres from the compose stack
- [x] #6 make generate is idempotent: running it twice leaves no git diff
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Pin buf, protoc-gen-go, protoc-gen-connect-go, sqlc and goose in tools.mk; make tools installs each with go install module@version into .tools/ (gitignored), verified by the Go checksum database
2. proto/tada/v1 placeholder service; buf.yaml and buf.gen.yaml with local plugins only, output in internal/gen/proto. Go only; TypeScript output is added when web/ has a package
3. Migration tool: goose (plan v3 already names it); record as ADR-0001 with atlas as the rejected alternative
4. db/migrations/00001 enables pgvector, with a down migration; sqlc reads db/migrations and db/queries and writes internal/gen/db for pgx/v5
5. dev/compose/compose.yaml with only the pinned pgvector Postgres and a healthcheck, because TASK-1.7 (the full core profile) has not been done; TASK-1.7 extends this file
6. Make targets: tools, lint-proto, generate, migrate-up, migrate-down, migrate-status, migrate-new; update READMEs
7. Verify: clean tool install, lint and generate, idempotence, migration up/down/up on the compose Postgres, sample query against it
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Martin chose goose (ADR-0001, Accepted) and approved a Postgres-only compose file ahead of TASK-1.7.
Evidence: (1) .tools deleted and reinstalled gives identical binaries by checksum. (2) buf lint passes, and exits non-zero on a broken proto; Go code is in internal/gen/proto and builds. (3) sqlc query GetExtensionVersion returned 1.0.0 from the compose Postgres. (5) goose up, down, up on the compose Postgres (pgvector 1.0.0, pg18); the extension and vector type are gone after down. (6) internal/gen checksum is unchanged after repeated make generate, and stale files are removed.
Cold make tools took 2m09s on this machine, so CI (TASK-1.4) should cache .tools keyed on tools.mk.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added the pinned codegen and migration toolchain: tools.mk with make tools, buf (Go and Connect) and sqlc (pgx/v5) generating into internal/gen through make generate, and goose migrations through make migrate-up, migrate-down, migrate-status and migrate-new. The first migration enables pgvector. ADR-0001 records goose over atlas. dev/compose/compose.yaml holds only Postgres for now; TASK-1.7 extends it. All criteria verified on this machine. Not included: TypeScript generation, which waits for a web/ package.
<!-- SECTION:FINAL_SUMMARY:END -->

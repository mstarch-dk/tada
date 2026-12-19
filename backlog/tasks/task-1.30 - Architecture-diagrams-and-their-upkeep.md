---
id: TASK-1.30
title: Architecture diagrams and their upkeep
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T07:17:00Z'
updated_date: '2026-12-19T07:22:00Z'
labels:
  - docs
milestone: m-0
dependencies: []
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 35000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The architecture is spread over plan v3, 15 ADRs and the threat model, and the only overview, the sketch in plan v3 section 1, no longer matches the accepted ADRs. Phase 1 adds services quickly, so an overview is needed that also stays correct.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `docs/architecture/` has diagrams for system context, services, pipeline, agent run, promotion and deployment, each showing what is built and what is planned
- [ ] #2 Every diagram names its sources and matches the accepted ADRs
- [x] #3 `make test` fails when a service in `cmd/` or compose is missing from the service table, or is marked built without existing
- [ ] #4 `make diagrams-check` renders every Mermaid block in `docs/` and fails on a syntax error
- [x] #5 CLAUDE.md, the ADR rules and the ADR template say when diagrams must be updated
- [x] #6 The threat model shows agentgateway and `mcp-gateway` separately, as ADR-0015 decided
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Branch from freshly fetched `origin/main`, which contains ADR-0015. The current branch is already merged.
2. Read the Backlog guides for creating and executing tasks. Create one task under TASK-1 with the criteria below, and add the review criterion to TASK-1.28, both with the CLI.
3. Write the six files. Keep each diagram to about 15 nodes, use the service names from `cmd/` and compose, and link each to its sources.
4. Add the test as `docs/architecture/architecture_test.go`. Use `gopkg.in/yaml.v3`, which is already an indirect dependency, to read `dev/compose/compose.yaml` with its anchors and merges.
5. Add `make diagrams-check` as `dev/diagrams-check.sh`, in the style of the existing scripts.
6. Update `CLAUDE.md`, `docs/adr/README.md`, `docs/adr/0000-template.md` and the root `README.md`. Add a dated note to plan v3 section 1 that points to `docs/architecture/`.
7. In the threat model's data-flow diagram and its flow table, separate agentgateway from `mcp-gateway`. ADR-0015 changed this flow, but only item O9 was updated.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Six files in docs/architecture. The test was tried with an extra directory in cmd/, a planned service marked built, and a file missing from the index; each made it fail. Open: the Mermaid diagrams and make diagrams-check have not been run yet, because the Mermaid CLI image could not be downloaded in the session.
<!-- SECTION:NOTES:END -->

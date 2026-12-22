---
id: TASK-21.6
title: Typed artifacts, and access to them by run
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:31Z'
updated_date: '2026-12-22T11:57:45Z'
field_updated_at:
  status: '2026-12-22T11:57:45.767Z'
  assignee: '2026-12-22T11:57:45.767Z'
  content: '2026-12-22T11:57:45.767Z'
labels:
  - phase-2
  - definitions
  - security
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67060
workflow_history:
  - at: '2026-12-22T07:39:32Z'
    status: To Do
  - at: '2026-12-22T11:57:45Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Steps of phase 2 hand work to each other: a plan, a reproduction test, a diff, review findings, gate results, questions. Plan v3 section 8.2 wants typed, schema-versioned, immutable artifacts as the only handoff, and steps that read only their declared inputs. The table artifacts exists, but no run can read one yet, which is why criterion 1 of TASK-10 is still open for artifacts. Output of one agent is untrusted input to the next, so the taint must travel with it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Artifact types plan, reproduction-test, diff, review-findings, gate-results and questions have JSON Schemas with a version, and a write that does not match is refused
- [ ] #2 An artifact cannot be changed after it is written
- [ ] #3 A step reads only the artifacts that its definition declares as input
- [ ] #4 Each artifact says whether it comes from untrusted content, and a step that reads it inherits that
- [ ] #5 With the token of run A, an artifact of run B is refused; this closes criterion 1 of TASK-10
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration 00016: artifacts say whether they are untrusted (default true, also for the writers of phase 1), services can only add to them, one artifact of each kind per step. New table step_inputs has what a step declared and exactly which artifact it got. steps.untrusted has the taint of the step.
2. Package internal/artifact: JSON Schemas with a version and Go types for plan, reproduction-test, diff, review-findings, gate-results and questions. Store.Begin fixes the inputs of a step from its definition, Store.Write checks and stores, Store.Inputs and Store.Read give only those inputs. Contents are in object storage under their hash, and the hash is checked when read.
3. Taint: a step is untrusted if its definition says so, if it reads text of people, or if one input is untrusted. What it writes gets the same mark; a writer cannot say otherwise.
4. Access with run tokens: audience artifacts in internal/runtoken, a token for it from internal/runcreds, and a read-only HTTP handler that takes run and step from the token. No service serves it yet.
5. make artifacts-test on a throwaway Postgres and MinIO, with the rights of the services: the five criteria, and criterion 1 of TASK-10 with tokens of runcreds. Retention: step_inputs goes with the run.
6. ADR-0033, threat model, diagrams, rule in dev/affected.
Not here: the interpreter (21.5) and the gates (21.7) adopt the package after merging.
<!-- SECTION:PLAN:END -->

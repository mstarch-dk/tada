---
id: TASK-21.6
title: Typed artifacts, and access to them by run
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:31Z'
updated_date: '2026-12-22T12:45:07Z'
field_updated_at:
  status: '2026-12-22T12:45:07.698Z'
  assignee: '2026-12-22T11:57:45.767Z'
  content: '2026-12-22T12:45:07.698Z'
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
modified_files:
  - .golangci.yml
  - Makefile
  - README.md
  - db/migrations/00016_typed_artifacts.sql
  - db/queries/artifacts.sql
  - dev/affected/affected_test.go
  - dev/affected/rules.go
  - dev/schema/migrations_test.go
  - dev/schema/rights_test.go
  - docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md
  - docs/adr/0033-a-step-gets-its-inputs-when-it-begins.md
  - docs/adr/README.md
  - docs/architecture/agent-run.md
  - docs/architecture/schema.md
  - docs/environments.md
  - docs/runbooks/check-audit-log.md
  - docs/threat-model.md
  - internal/README.md
  - internal/artifact/README.md
  - internal/artifact/artifact.go
  - internal/artifact/handler.go
  - internal/artifact/schema.go
  - internal/artifact/schema_test.go
  - internal/artifact/store_test.go
  - internal/artifact/types.go
  - internal/recordeddata/database_test.go
  - internal/runcreds/forgejo_test.go
  - internal/runcreds/runcreds.go
  - internal/runcreds/runcreds_test.go
  - internal/runtoken/runtoken.go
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
  - at: '2026-12-22T12:19:58Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-22T12:45:07Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Steps of phase 2 hand work to each other: a plan, a reproduction test, a diff, review findings, gate results, questions. Plan v3 section 8.2 wants typed, schema-versioned, immutable artifacts as the only handoff, and steps that read only their declared inputs. The table artifacts exists, but no run can read one yet, which is why criterion 1 of TASK-10 is still open for artifacts. Output of one agent is untrusted input to the next, so the taint must travel with it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Artifact types plan, reproduction-test, diff, review-findings, gate-results and questions have JSON Schemas with a version, and a write that does not match is refused
- [x] #2 An artifact cannot be changed after it is written
- [x] #3 A step reads only the artifacts that its definition declares as input
- [x] #4 Each artifact says whether it comes from untrusted content, and a step that reads it inherits that
- [x] #5 With the token of run A, an artifact of run B is refused; this closes criterion 1 of TASK-10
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence, on 2026-12-22, commit 699eb32 on origin/main e8f77a7. make artifacts-test runs on a real Postgres and MinIO with the rights of orchestrator-worker:
- #1 TestKinds and TestRefused (unit), TestWrite: six schemas, version 1 in the content and in the table. A missing or unknown field, another version or another kind is refused, and no row is written. FuzzCheck ran 669,000 times without a finding.
- #2 TestNoChange: the package refuses a second content, Postgres refuses UPDATE and DELETE to tada_service (also in rights_test.go), and a replaced object is noticed by its hash when read. The storage itself does not refuse the replacement.
- #3 TestInputs: an undeclared, an older and a later artifact of the same run are refused.
- #4 TestTaint: the mark goes on over several steps, and rows of the phase 1 writers count as untrusted.
- #5 TestOneRunCannotReadAnother: over HTTP with tokens that internal/runcreds signed.

make check passed: migrations-test, recorded-data-test, artifacts-test, dev-e2e (TestFlow uses the existing writers), credentials-test. kind-e2e was only recommended, and skipped: the migration is the same as on compose, and nothing else for the cluster changed.

Still to be wired, nothing uses the package yet:
- TASK-21.5 [PipelineInterpreter]: Store.Begin after the step is running, with Inputs and Trifecta.UntrustedContent of the agent; Read for the prompt; Write before the step ends, so before agentrun.End, which ends the step itself. work-item, answers and pr-feedback are not in the store. Carry Ref in workflows, not content.
- TASK-21.7 [Gates as definitions]: Begin with the inputs of the gates and false, then Write GateResults before gates.Postgres.End, which ends the step. The schema has the outcomes passed, failed and error: the planned outcome quarantined has to be added to schemas/gate-results.v1.schema.json, which is safe while nothing has written one.
- The first agent that fetches or writes an artifact itself (perhaps TASK-21.10 [Independent reviewer]): a service that serves artifact.Handler, a way to it from the sandbox, and ArtifactToken into the sandbox. bugfix does not pass it on.
- Order of merging: 00016 must come after 00015 (TASK-21.1) and before 00017 (TASK-21.7), because goose refuses a missing number.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Steps can hand work to each other as typed artifacts: six kinds with versioned JSON Schemas, fixed once written, readable only by a step whose definition declares them, with a mark for untrusted content that passes on. The token of one run is refused for an artifact of another, which closes criterion 1 of TASK-10. New: internal/artifact, migration 00016, ADR-0033, make artifacts-test.

Merged as https://github.com/mstarch-dk/tada/pull/77. make check passed on 1e504c4, before main with migration 00015 was merged in. At the request of the owner it was not repeated on the combination, so migrations-test has no result there yet; the check of TASK-21.7 is to cover it. kind-e2e was skipped.

Nothing uses the package yet. What TASK-21.5 [PipelineInterpreter] and TASK-21.7 [Gates as definitions] have to wire is in the notes.
<!-- SECTION:FINAL_SUMMARY:END -->

---
id: TASK-3
title: 'Recorded data: access, retention and checked redaction'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-18T13:21:00Z'
updated_date: '2026-12-21T19:02:00Z'
labels:
  - security
milestone: m-1
dependencies:
  - TASK-1.15
  - TASK-12.2
references:
  - docs/threat-model.md
  - plans/01-platform-plan-v3.md
priority: high
type: feature
ordinal: 32000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Transcripts and recorded activities hold private code and any secret that an agent saw. Plan v3 requires redaction and a retention policy, but says neither who may read the data, nor how long it stays, nor how we know that redaction works. Needed in phase 1, when recording starts. Open item O3 of the threat model; threat T13. What model providers keep is a separate question, in TASK-1.21.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 It is documented who may read recorded data, per repository, and how long each kind is kept
- [x] #2 Data past its retention period is deleted automatically, shown by a test
- [x] #3 Reading a transcript leaves an entry in the audit log
- [x] #4 Canary secrets placed in a repository, an environment variable and a tool result are absent from Postgres, object storage, logs and traces after a run; the test runs in CI
- [x] #5 It is documented what redaction does not catch
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Inventory of recorded data and who reads it; ADR-0027 with proposed values per kind, for the owner to confirm.
2. Migration: table data_rules (default row and one per repository, read-only for services), runs.transcript_deleted_at, no foreign keys from events to runs and work items, and a SECURITY DEFINER function that deletes only an expired run and writes its own entry in the audit log.
3. internal/retention: orchestrator-worker deletes objects by prefix, then rows, hourly. Rights to list and delete in two buckets. make retention-test on throwaway Postgres and MinIO.
4. RunService.GetTranscript and tada transcript: role per repository, the audit entry is written before anything is returned.
5. Redaction gaps found in the inventory: provider errors, summaries of gates, step end reasons.
6. Whole-run canary test in make dev-e2e: a secret in the repository, an environment variable and a tool result; search Postgres, object storage, logs, Temporal, Loki and Tempo.
7. Docs: ADR, threat model T13/O3/checklist, environments, runbook, services diagram, what redaction misses.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Differs from the plan: the package is internal/recordeddata with make recorded-data-test, and the RPC is TranscriptService.GetTranscript. Evidence: 1 and 5 in ADR-0027; 2 and 3 by make recorded-data-test (TestExpiry, TestCrash, TestTranscript); 4 by TestFlow in make dev-e2e, passed on 2df7292. Criterion 4 stays open, because CI does not run dev-e2e. The owner must confirm the periods and roles, what the pilot backups keep, and whether make check is enough for criterion 4. The task stays In Progress until then.

2026-12-21, decided by the owner: the periods and roles of ADR-0027; transcripts stay out of the pilot's backups; make check, which runs the canary test in make dev-e2e, is enough for criterion 4 instead of a job in CI. The pilot will probably be shut down before 365 days; the lock does not prevent that.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Transcripts are deleted 30 days after a run and runs with their evidence 180 days after the last use, by orchestrator-worker, with the time checked in the database. Settings per repository are in data_rules. tada transcript needs a role and writes to the audit log first. A canary test over a whole run finds no secret in Postgres, object storage, logs, Temporal or traces. The pilot locks copies of the audit log for 365 days, and its backups have no transcripts. Pull request 54. Known limit: the branches run/<id> stay in staging, because the branch protection refuses to delete them.
<!-- SECTION:FINAL_SUMMARY:END -->

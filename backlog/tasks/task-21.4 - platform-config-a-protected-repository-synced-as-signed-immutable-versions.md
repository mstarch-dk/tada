---
id: TASK-21.4
title: 'platform-config: a protected repository, synced as signed immutable versions'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:30Z'
updated_date: '2026-12-23T20:38:56Z'
field_updated_at:
  status: '2026-12-23T20:38:56.004Z'
  assignee: '2026-12-22T13:26:12.138Z'
  content: '2026-12-23T20:38:56.004Z'
labels:
  - phase-2
  - definitions
  - security
  - pilot
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - >-
    docs/adr/0020-pin-images-by-digest-and-sign-them-when-a-cluster-can-check-it.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67040
workflow_history:
  - at: '2026-12-22T07:39:31Z'
    status: To Do
  - at: '2026-12-22T13:26:12Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T15:44:59Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-23T20:38:56Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Definitions decide what agents may do and how they are judged, so whoever can change them can switch off every control (threat T17). Plan v3 keeps them in a platform-config repository that is a protected path, and syncs them into Postgres as immutable, content-hashed and signed versions. How they are signed is open; ADR-0020 deferred signing of images, which is a different question.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 platform-config is a repository on Forgejo whose main is protected as in ADR-0016, and cmd/protection checks it
- [x] #2 A merged change is synced into Postgres as an immutable version with its content hash; an old version stays readable
- [x] #3 An ADR decides how versions are signed, and an unsigned or unapproved change is refused by the sync
- [x] #4 The run manifest names the version of every definition that a run used
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Seed platform-config on the local Forgejo and protect it
2. ADR-0036: how versions are signed
3. Sync signed tags into Postgres, append-only
4. Name the versions in the run manifest
5. Pilot, after the yes of the owner (open)
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decisions of the user (ADR-0036): the owner signs each version with an SSH key of their own; the rule for signed commits on main of platform-config is dropped, because Forgejo then refuses every merge without a key on the server.

Evidence: #1 TestDefinitions in protection-test. #2 TestVersions in definitions-test, rights tests in migrations-test. #3 TestRefused, TestChangedInPostgres, TestVerify. #4 TestGates in bugfix-test (f34e749) and checkDefinitions in dev-e2e (a382298).

Runs still use the definitions in the binary; the manifest names the version with the same text. Kind does not run the sync.

The user stopped the last make check to shut down the computer: promotion-test, scan and bugfix-test have not run since the merges of TASK-21.7, 21.20 and 12.20. They passed on f34e749.

Criterion 5 needs: the yes of the owner; a signing key made by the owner; an own Forgejo account of the owner on the pilot; organisation tada with platform-config, protected with FORGEJO_OWNER; read access for tada-bot; the signers file mounted into orchestrator-worker with DEFINITION_SIGNERS; migration 00018; signed version 1; an alert for refused versions; a step in deploy/pilot/test/run.sh.

Renumbered: the migration is now 00020, because TASK-21.10 merged 00019 first. Read 00020 for 00018 above.

2026-12-23: The criterion for the pilot moved to 21.31 [Phase 2 on the pilot]. All others are met, with the evidence in the notes.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Closed on 2026-12-23 by decision of the owner. The criterion for the pilot moved to 21.31 [Phase 2 on the pilot]. All others are met, with the evidence in the notes.
<!-- SECTION:FINAL_SUMMARY:END -->

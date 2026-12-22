---
id: TASK-21.4
title: 'platform-config: a protected repository, synced as signed immutable versions'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:30Z'
updated_date: '2026-12-22T13:26:12Z'
field_updated_at:
  status: '2026-12-22T13:26:12.138Z'
  assignee: '2026-12-22T13:26:12.138Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Definitions decide what agents may do and how they are judged, so whoever can change them can switch off every control (threat T17). Plan v3 keeps them in a platform-config repository that is a protected path, and syncs them into Postgres as immutable, content-hashed and signed versions. How they are signed is open; ADR-0020 deferred signing of images, which is a different question.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 platform-config is a repository on Forgejo whose main is protected as in ADR-0016, and cmd/protection checks it
- [ ] #2 A merged change is synced into Postgres as an immutable version with its content hash; an old version stays readable
- [ ] #3 An ADR decides how versions are signed, and an unsigned or unapproved change is refused by the sync
- [ ] #4 The run manifest names the version of every definition that a run used
- [ ] #5 After the owner's yes, it runs on the pilot, and the proof of the pilot covers it
<!-- AC:END -->

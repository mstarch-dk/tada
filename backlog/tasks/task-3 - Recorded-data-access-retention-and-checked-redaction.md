---
id: TASK-3
title: 'Recorded data: access, retention and checked redaction'
status: To Do
assignee: []
created_date: '2026-12-18T13:21:00Z'
updated_date: '2026-12-19T20:42:00Z'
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
- [ ] #1 It is documented who may read recorded data, per repository, and how long each kind is kept
- [ ] #2 Data past its retention period is deleted automatically, shown by a test
- [ ] #3 Reading a transcript leaves an entry in the audit log
- [ ] #4 Canary secrets placed in a repository, an environment variable and a tool result are absent from Postgres, object storage, logs and traces after a run; the test runs in CI
- [ ] #5 It is documented what redaction does not catch
<!-- AC:END -->

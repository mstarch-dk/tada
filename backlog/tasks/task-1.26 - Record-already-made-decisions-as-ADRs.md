---
id: TASK-1.26
title: Record already-made decisions as ADRs
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - adr
milestone: m-0
dependencies:
  - TASK-1.2
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 27000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Several decisions were made in planning chat (language, workflow engine, git layering, executors, infrastructure approach, test tiers). Without ADRs their reasoning and alternatives are lost, and they cannot be revisited cleanly.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Separate ADRs exist for: Go control plane with React/TS UI; Temporal; Postgres; Forgejo staging layer with GitHub as product; wrapped-CLI executors by default with native loop deferred; MVP infrastructure cut list and growth path; local-dev test tiers
- [ ] #2 Each states the alternatives considered (from the conversation and plans) and a revisit trigger
- [ ] #3 Each links to the relevant plan v3 section
- [ ] #4 All are Accepted
<!-- AC:END -->

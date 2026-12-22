---
id: TASK-30.5
title: See whether a run goes in a sound direction
status: To Do
assignee: []
created_date: '2026-12-22T21:07:53Z'
labels:
  - ui
  - observability
dependencies:
  - TASK-30.4
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-30
priority: low
type: feature
ordinal: 90000
workflow_history:
  - at: '2026-12-22T21:07:53Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Left for a later phase by the owner on 2026-12-22. An operator should see early whether a run is sound, or whether to switch it to a more manual mode. Two sources have to stay apart: what the agent says (plan, assumptions, changes of the plan) and what tada measures (files outside the plan, the same failure again, time and cost against usual runs). Only the second can be trusted without a look. TASK-21.23 already records what this needs, because it cannot be added afterwards.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 One view of a run answers in under a minute: where it is in its plan, what it assumed, what changed from the plan, and what it cost
- [ ] #2 What the agent says and what tada measured are shown apart
- [ ] #3 Signs of a wrong direction are measured on recorded runs before one is shown as a warning, with how often it was right
- [ ] #4 The mode can be changed from this view
- [ ] #5 A sign never stops a run or changes its mode by itself
<!-- AC:END -->

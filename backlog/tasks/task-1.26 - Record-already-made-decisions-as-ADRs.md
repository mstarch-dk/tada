---
id: TASK-1.26
title: Record already-made decisions as ADRs
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T19:45:00Z'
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
- [x] #1 Separate ADRs exist for: Go control plane with React/TS UI; Temporal; Postgres; Forgejo staging layer with GitHub as product; wrapped-CLI executors by default with native loop deferred; MVP infrastructure cut list and growth path; local-dev test tiers
- [x] #2 Each states the alternatives considered (from the conversation and plans) and a revisit trigger
- [x] #3 Each links to the relevant plan v3 section
- [x] #4 All are Accepted
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Recover the alternatives that were actually offered: the planning session of 2026-12-17, plans v1 to v3 and the two reviews. Where no alternative was compared, say so.
2. Write ADR-0007 to ADR-0013, one per decision in criterion 1, each with a link to its section of plan v3 and a revisit trigger.
3. Where a later ADR already changed a decision (0003, 0005), say what still holds.
4. Check links and anchors with a script, and facts about the current state against the repository.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
The alternatives come from the planning session of 2026-12-17 (options shown to the owner), plans v1 to v3 and the reviews. Where planning compared nothing (Postgres, React, k3d or kind), the ADR says so. Most revisit triggers, and the conditions in ADR-0012, were written now and not during planning. ADR-0011 and ADR-0012 say what ADR-0003 and ADR-0005 changed since. All 43 relative links and anchors in docs/adr were checked with a script.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0007 to ADR-0013 record the decisions made during planning: Go with a React/TypeScript UI, Temporal, Postgres, Forgejo with GitHub, existing agents instead of an own loop, the MVP infrastructure cut list, and the test tiers. Status is Accepted, because the owner made these decisions on 2026-12-17. The plan did not change, so it needs no note. The owner should read the revisit triggers, which are new.
<!-- SECTION:FINAL_SUMMARY:END -->

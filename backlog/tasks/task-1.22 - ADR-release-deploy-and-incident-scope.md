---
id: TASK-1.22
title: 'ADR: release, deploy and incident scope'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-19T20:11:00Z'
labels:
  - adr
  - scope
milestone: m-0
dependencies:
  - TASK-1.2
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 23000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The plan stops at the merged product PR by default, but revert and rework metrics need production signals linked back to runs. Leaving the boundary implicit would make phase 4 metrics unbuildable or scope-creep into deployment.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The ADR states where tada responsibility ends (default: merged product PR) or the alternative chosen
- [x] #2 It lists the production signals to ingest (reverts, incident labels, alert webhooks) and how each is linked to the originating run
- [x] #3 It states what is deferred to phase 6 (release and incident pipelines)
- [x] #4 Status is Accepted with the owner as decider
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Check the facts of the pilot: merge methods, labels, releases, reverts. 2. Draft the ADR as Proposed. 3. Owner decides. 4. On acceptance: notes in plan v3 (3.4, 3.5), promotion.md, a task for phase 1.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-19: ADR-0018 is drafted with status Proposed: tada ends at the merged product pull request and only watches after it. Waiting for the owner's decision.

2026-12-19: the owner accepted ADR-0018.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0018 is accepted by the owner: tada's job ends at the merged product pull request. For 30 days after it, tada records reverts, Caused-by lines, incident labels and alerts, and links them to the run; only certain links count. Release, deploy, rollback and incident pipelines, and alerts that start runs, wait for phase 6. Plan v3 (3.4, 3.5), the architecture documents and TASK-11 follow from it. Nothing is built yet.
<!-- SECTION:FINAL_SUMMARY:END -->

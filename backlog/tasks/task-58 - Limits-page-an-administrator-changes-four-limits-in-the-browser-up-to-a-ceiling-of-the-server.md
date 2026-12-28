---
id: TASK-58
title: >-
  Limits page: an administrator changes four limits in the browser, up to a
  ceiling of the server
status: Done
assignee:
  - '@claude'
created_date: '2026-12-28T20:04:56Z'
updated_date: '2026-12-28T21:01:30Z'
field_updated_at:
  status: '2026-12-28T21:01:30.667Z'
  content: '2026-12-28T21:01:30.667Z'
labels: []
milestone: m-2
dependencies: []
references:
  - docs/limits/limits.yaml
  - docs/adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md
  - docs/threat-model.md
priority: medium
type: feature
ordinal: 156000
workflow_history:
  - at: '2026-12-28T20:04:57Z'
    status: In Progress
  - at: '2026-12-28T21:01:30Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Of the 226 limits in docs/limits, none can be changed on the pages. The owner asked on 2026-12-28 which hardcoded values should be adjustable without a rebuild. About 150 stay constants: they protect stability, or belong together in pairs. Prompts, gates and pipelines come with 21.34. Four depend on the installation and cost only money or waiting when they are wrong: the cost of a day, the cost of planning, the runs at once and the open changes. api may not change limits on purpose (threat T24), so a ceiling that only the server raises has to bound what a taken-over api can do. The owner accepted the new text of ADR-0026 with this plan.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 An administrator changes day-cost, planning-cost, runs-at-once and open-changes on the page Limits, with a reason, and the change is in the audit log with person, reason and both values
- [x] #2 The page and the database refuse a value above the ceiling, and only the command on the server raises a ceiling
- [x] #3 api can change neither a ceiling nor any other limit in the database
- [x] #4 Everybody with a role sees all limits of run_controls; an operator, an approver and an assistant cannot change them
- [x] #5 The limit for open changes comes from the database, and an update of tada keeps the values and behaviour of an installation
- [x] #6 ADR-0026, the map of limits, the threat model, the schema and the guides for administrators match
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration 00061 (00060 belongs to TASK-57): open_changes, four ceilings that begin at the present values, checks, rights for api on the four values only.
2. runcontrol: the limits get a ceiling; MaxOpenChanges is read from the row; the server command also sets ceilings and raises one when its value goes above.
3. GetLimits and SetLimits in ControlService; the second needs ChangeBudgets. No rule about the age of the login: TASK-57 removes it.
4. Page Limits. 5. ADR-0026, limits.yaml, T24, schema, runbook, admin guide. 6. Tests, a try in the local stack, make check once.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The page Limits changes day-cost, planning-cost, runs-at-once and open-changes, up to a ceiling that only orchestrator-worker limits on the server raises. Postgres checks the ceiling, and tada_api may write these four values only. The limit for open changes was the constant MaxOpenChanges.

Verified: make check passed on 4ba3973f with all required suites. A try with the real api and the server command on a throwaway database: an operator and a value above the ceiling were refused, and raising worked after the server raised the ceiling.

Not done: clicking through the form in a real browser (component tests and screenshots cover the page), and two runs by hand in the local stack (make runcontrol-test covers admission). Skipped recommended suites: kind-e2e, kill-test.

Different from the plan: no rule about the age of the login, because TASK-57 removes it everywhere. Merge the pull request of TASK-57 first: it has migration 00060, this one 00061.
<!-- SECTION:FINAL_SUMMARY:END -->

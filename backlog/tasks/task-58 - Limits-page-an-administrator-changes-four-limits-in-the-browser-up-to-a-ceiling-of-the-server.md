---
id: TASK-58
title: >-
  Limits page: an administrator changes four limits in the browser, up to a
  ceiling of the server
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-28T20:04:56Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Of the 226 limits in docs/limits, none can be changed on the pages. The owner asked on 2026-12-28 which hardcoded values should be adjustable without a rebuild. About 150 stay constants: they protect stability, or belong together in pairs. Prompts, gates and pipelines come with 21.34. Four depend on the installation and cost only money or waiting when they are wrong: the cost of a day, the cost of planning, the runs at once and the open changes. api may not change limits on purpose (threat T24), so a ceiling that only the server raises has to bound what a taken-over api can do. The owner accepted the new text of ADR-0026 with this plan.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 An administrator changes day-cost, planning-cost, runs-at-once and open-changes on the page Limits, with a reason, and the change is in the audit log with person, reason and both values
- [ ] #2 The page and the database refuse a value above the ceiling, and only the command on the server raises a ceiling
- [ ] #3 api can change neither a ceiling nor any other limit in the database
- [ ] #4 Everybody with a role sees all limits of run_controls; an operator, an approver and an assistant cannot change them
- [ ] #5 The limit for open changes comes from the database, and an update of tada keeps the values and behaviour of an installation
- [ ] #6 ADR-0026, the map of limits, the threat model, the schema and the guides for administrators match
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration 00061 (00060 belongs to TASK-57): open_changes, four ceilings that begin at the present values, checks, rights for api on the four values only.
2. runcontrol: the limits get a ceiling; MaxOpenChanges is read from the row; the server command also sets ceilings and raises one when its value goes above.
3. GetLimits and SetLimits in ControlService; the second needs ChangeBudgets. No rule about the age of the login: TASK-57 removes it.
4. Page Limits. 5. ADR-0026, limits.yaml, T24, schema, runbook, admin guide. 6. Tests, a try in the local stack, make check once.
<!-- SECTION:PLAN:END -->

---
id: TASK-21.29
title: Plan that an agent leaves with its change
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T20:38:46Z'
updated_date: '2026-12-24T11:28:14Z'
field_updated_at:
  status: '2026-12-24T11:28:14.926Z'
  assignee: '2026-12-24T08:46:12.881Z'
  content: '2026-12-24T11:28:14.927Z'
labels:
  - phase-2
  - definitions
milestone: m-2
dependencies:
  - TASK-21.26
references:
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - >-
    docs/adr/0041-steps-hand-over-typed-artifacts-and-budgets-only-lower-limits.md
  - internal/bugfix/pipeline.go
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 109000
workflow_history:
  - at: '2026-12-23T20:38:47Z'
    status: To Do
  - at: '2026-12-24T08:46:12Z'
    from: To Do
    status: In Progress
  - at: '2026-12-24T11:28:14Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0039 lets the agent choose how it works and say so in a plan, which it leaves together with the change. Four tasks rely on that plan: 21.8 [Test integrity], 21.16 [Acceptance traceability], 21.27 [Checks by type] and 21.23 [General pipeline]. Nothing makes it yet: supportedAgent in internal/bugfix/pipeline.go takes only a diff from an agent, and the schema plan.v1 has only steps and risks.

This is the plan of one change. The plan of 29.10 [Planner], which cuts a specification into items, is something else.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 An agent step can leave a plan and a diff together, and both are stored as artifacts before the step ends
- [x] #2 Version 2 of the artifact plan has the types of work, how each criterion is shown (by which test, or not shown), the assumptions, each existing test that changes with its criterion, and what was not done
- [x] #3 A run can also end with a question, with a proposal to split (drafts, with the tool of 29.8), or with nothing to do and the reason; the item then goes to the state that ADR-0039 names
- [x] #4 A missing or malformed plan never takes a check away, shown with a hostile plan
- [x] #5 Each version of the plan and each assumption is kept with its time, so that TASK-30.5 can show them later
- [x] #6 It runs with the fake model on compose
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Artifact plan version 2 (internal/artifact): end, types, criteria with their test or why not shown, assumptions, changed tests with criterion, not done; steps and risks stay as options. The names of the types are those of the backlog.
2. The agent writes one file outside the repository, /workspace/plan.json (ADR-0039: a short file). agentrun reads it while the agent works and at its end, so tada sets the times. Table plan_versions has each version that was seen.
3. A step always leaves an artifact plan. If the agent left none or a wrong one, tada writes an empty one with the reason, so that no later check reads the plan of an earlier try.
4. The plan also says how the work ended: change, question, split or nothing_to_do. Implement returns only that word, the workflow ends the run, and End changes the item in the transaction that ends the run: question -> needs_info with the question on the item, nothing to do -> declined with the reason, split -> needs_person with the drafts named.
5. tada checks each such end: drafts must exist and come from this item; nothing_to_do only without any change in the run. Otherwise a person gets the item.
6. runs.ended_with says which end it was, for 21.22. The run counts as stopped, like one that asked with backlog/ask, so it is no failure of the repository.
7. The implementer leaves a plan and reads its earlier one in the next try. No gate reads the plan yet: 21.8, 21.16 and 21.27.
8. Tests: schema, hostile plans, workflow, database, and bugfix-test with fake agents. Docs, diagrams, threat model, notes on ADR-0039 and 0041.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Changed from the plan: runs.ended_with became runs.end_kind of 21.22, which was merged first; the plan's nothing_to_do is not_needed there. The migration is 00037. Limits that stay: agents do not read answers to questions yet (21.15), so a person puts the answer into the description and releases the item again; ADR-0039 names no state for a proposal to split, so it is needs_person. TestExecutors/openhands/steer had a race in its script, which is fixed here.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The implementer leaves a plan (artifact plan, version 2) with its change, both stored before the step ends. A run can end with a question (needs_info), a proposal to split (needs_person, with the drafts) or nothing to do (declined, with the reason). A plan that is missing, malformed or lies takes no gate away: TestGates compares the gates with and without a hostile plan. plan_versions and plan_assumptions keep each version and assumption with the time of tada. No gate reads the plan yet: that is for 21.8, 21.16 and 21.27.

Evidence: make check passed on ab1959c, with dev-e2e on compose, kind-e2e, bugfix-test (TestPlan, TestEnds, TestGates), backlog-test (TestSettle, TestCheckSplit) and agentrun-test; kill-test on 4fbbff6; agentrun-test with gVisor on 8944018. Only the fake model was used, so the effect of the longer instructions on a real model is not measured. Pull request: https://github.com/mstarch-dk/tada/pull/123
<!-- SECTION:FINAL_SUMMARY:END -->

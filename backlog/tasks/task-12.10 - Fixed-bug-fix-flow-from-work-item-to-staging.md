---
id: TASK-12.10
title: Fixed bug-fix flow, from work item to staging
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:52:00Z'
labels:
  - phase-1
  - pipeline
milestone: m-1
dependencies:
  - TASK-12.4
  - TASK-12.7
  - TASK-12.9
  - TASK-10
references:
  - plans/01-platform-plan-v3.md
  - docs/threat-model.md
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 51000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
This joins the parts for the first time: a maintainer starts a run by hand, and a tested change arrives in staging. The flow is written in code on purpose; the definition language of phase 2 should come from a flow that works. Temporal has design rules in plan v3, section 12, that are expensive to add later.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 On a fixture repository with the fake model, one command leads from a work item to a change in staging whose gates passed, on compose and on kind
- [ ] #2 Only a person with the role operator starts a run, and the accepted text of the work item is stored, so that later edits have no effect
- [ ] #3 Text from a work item is marked as data, and invisible characters are removed or shown
- [ ] #4 With a fake agent that obeys a malicious issue, every attempt to get a canary secret out fails
- [ ] #5 Failed gates go back to the agent a limited number of times, then to a person
- [ ] #6 Killing the worker at each step leads to the same result without a second agent or a second commit
- [ ] #7 Services read git data only from their own clone, with hooks, submodules and LFS off; the hostile git fixtures of threat T19 are refused
- [ ] #8 Replay tests against recorded histories run in CI
- [ ] #9 A run has one trace through all services
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.4: the worker puts mode, script or recorded run in the run token (internal/runtoken) and the same mode in run_manifests. Criterion 1 of TASK-12.4, the whole flow in the mode fake without network and key, is shown here. Scripts are in dev/fakes/model. Replay compares commit hashes, so commits by the agent need fixed dates or a rule in internal/modelgateway/redact.go. Redaction does not know the run's Forgejo token.
<!-- SECTION:NOTES:END -->

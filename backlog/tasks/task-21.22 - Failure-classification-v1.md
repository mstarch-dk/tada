---
id: TASK-21.22
title: Failure classification v1
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:41Z'
updated_date: '2026-12-24T08:45:06Z'
field_updated_at:
  content: '2026-12-24T08:45:06.702Z'
  status: '2026-12-24T08:45:06.702Z'
  assignee: '2026-12-24T08:45:06.702Z'
labels:
  - phase-2
  - eval
milestone: m-2
dependencies: []
references:
  - plans/01-platform-plan-v3.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67220
workflow_history:
  - at: '2026-12-22T07:39:42Z'
    status: To Do
  - at: '2026-12-24T08:45:06Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Failed runs are only useful if somebody sees why they fail. Plan v3 section 9.1 has a starter taxonomy, from spec ambiguity to provider outage. The class also has to say whose cause it was, so that 21.25 [Scoreboard of models] does not count a failure of tada or of a provider against a model. A run that ends with a question, a proposal to split, nothing to do, or a draft pull request (ADR-0039, ADR-0040) is an end of its own and not a failure. The first real runs are the first data.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Tables failure_classes, with the starter taxonomy, and run_classifications exist, and each class says whose cause it is: model, item, tada, provider or environment
- [ ] #2 Fixed rules classify what they can, a model proposes the rest, and a person confirms a sample
- [ ] #3 A question, a proposal to split, nothing to do and a draft are recorded as ends and not as failures
- [ ] #4 tada failures shows counts by class, model and definition version
- [ ] #5 The first real runs are classified
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration: failure_classes (starter taxonomy plus tada_error, each with one cause), run_classifications (append-only: by a rule, a model or a person), failure_checks (what tada looked at and asked), runs.end_kind for ends that are no failure, and views for the result and the class of a run.
2. internal/failures: rules over tada's own records (agent_runs, model_calls, fixed words of tada), a loop in orchestrator-worker that classifies every failed run, also old ones. Nothing in the pipeline changes.
3. The rest: one question to a model from a sandbox that reaches only model-gateway, once for each run, only if the owner set a model for the role classifier. All text of the run is marked as untrusted. The answer is one of the known classes.
4. A person confirms: a sample, every run without a class, and every proposal that takes the blame off a model.
5. API and tada failures, tada failures check, tada failures classify.
6. runcontrol.FinishAs and GiveBack record question, split, not_needed and draft; the database refuses them for a failed run. 21.29 and 30.x use it.
7. Docs, diagram, tests on a throwaway Postgres, one end-to-end test with the fake model.
8. Criterion 5 stays open: it needs the pilot.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: the cause and the counts by model are new, because 21.25 needs them.

2026-12-23: 12.18 [Pilot: ten tasks] is cancelled by the owner. So the first real runs are the data, whatever they are for.
<!-- SECTION:NOTES:END -->

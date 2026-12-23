---
id: TASK-21.22
title: Failure classification v1
status: To Do
assignee: []
created_date: '2026-12-22T07:39:41Z'
updated_date: '2026-12-23T20:45:05Z'
field_updated_at:
  content: '2026-12-23T20:45:05.899Z'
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: the cause and the counts by model are new, because 21.25 needs them.

2026-12-23: 12.18 [Pilot: ten tasks] is cancelled by the owner. So the first real runs are the data, whatever they are for.
<!-- SECTION:NOTES:END -->

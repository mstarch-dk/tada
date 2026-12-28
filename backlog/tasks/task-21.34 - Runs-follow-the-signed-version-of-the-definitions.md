---
id: TASK-21.34
title: Runs follow the signed version of the definitions
status: To Do
assignee: []
created_date: '2026-12-28T15:46:09Z'
labels: []
dependencies:
  - TASK-21.33
references:
  - docs/adr/0036-the-owner-signs-each-version-of-the-definitions.md
  - docs/threat-model.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 148000
workflow_history:
  - at: '2026-12-28T15:46:10Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found in the review of the general pipeline (TASK-21.24); the owner agreed to this task on 2026-12-28. A run takes its agents, prompts, pipelines, gates and guides from the binary of tada. The versions that the owner signs in platform-config are checked and stored, and the manifest of a run only names the one with the same text. So the signature protects the record, and does not decide what an agent is told (threat T17). It is no condition for the first real run of the general pipeline: the binary comes from a commit that the owner merged. ADR-0036 says that this is not built, so its text changes with this task, after the owner has accepted it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A run follows the newest signed version that was valid when it began, and keeps it to its end, also after a restart of the worker
- [ ] #2 Without a valid version no run begins, and a person sees why
- [ ] #3 A version that this tada cannot follow is refused before a run costs anything, and an update of tada and a new version can come in either order
- [ ] #4 The manifest names the version that the run followed
- [ ] #5 The owner has accepted the new text of ADR-0036, and the threat model and the runbook say what the signature now protects
<!-- AC:END -->

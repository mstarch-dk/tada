---
id: TASK-63.10
title: 'Providers: two merged changes in sharpquill'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:38Z'
labels:
  - languages
  - pilot
  - spend
dependencies:
  - TASK-63.9
references:
  - docs/research/language-providers.md
  - docs/research/success-criteria.md
parent_task_id: TASK-63
priority: medium
type: task
ordinal: 175000
workflow_history:
  - at: '2026-12-29T19:46:40Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The proof that the owner asked for. The owner chooses two small items outside of what ADR-0006 refuses, one in the C# backend and one in the Nuxt applications, releases them, approves in tada and merges on GitHub. Real models cost money: the limit is 2 euros for each run.

Sharpquill is an example. What counts as much as the two changes is what stopped, and whether the cause is in the core, in a provider or in the environment.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 One change in C# and one in the Nuxt applications are merged by a person, and tada recorded them
- [ ] #2 The reviewer of tada looked at at least one of them, and its findings were judged by a person
- [ ] #3 Model, cost, time and each stop are written down for both, with the layer that caused it
- [ ] #4 Each gap has a task, and docs/capabilities says what tada can do now
- [ ] #5 How often test_integrity, existing_tests and criteria needed a person is in the draft epic about cross-language test integrity
<!-- AC:END -->

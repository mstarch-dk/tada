---
id: TASK-21.10
title: Independent reviewer from another model family
status: To Do
assignee: []
created_date: '2026-12-22T07:39:34Z'
labels:
  - phase-2
  - gates
  - spend
milestone: m-2
dependencies:
  - TASK-21.1
  - TASK-21.6
references:
  - docs/research/success-criteria.md
  - docs/threat-model.md
  - docs/adr/0017-approve-mistral-for-public-and-private-code.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67100
workflow_history:
  - at: '2026-12-22T07:39:34Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The baseline shows what is missing: a check that finds faults which tests miss. In the baseline, Claude Code did that by hand outside the process. This is the reviewer that does it inside tada, and criterion 1 is its target: at least 4 of 5 wrong patches stopped, at most 2 of 8 right ones. The reviewer reads a diff that can address it (lethal trifecta table), so it cannot push or approve, and its findings are advice to a gate. It is built as a step that the eval harness can run on its own, so that it is measured before the pipeline of 21.23 [Bug-fix pipeline v2] uses it. Recording it costs money; replays do not.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A reviewer step gets the diff and the deterministic findings of the gates first, and returns review-findings with severity, file, line and whether it blocks
- [ ] #2 The validator refuses a reviewer of the same model family as the implementer
- [ ] #3 The reviewer runs without internet and on the version of the code before the fix
- [ ] #4 Text of findings is shown safely to a person, and never goes to GitHub without the approval
- [ ] #5 On the replay set the stopped wrong and right patches are reported against criterion 1, with k = 3
- [ ] #6 The recording is replayable, so make test runs the reviewer on the fixture suite without cost
<!-- AC:END -->

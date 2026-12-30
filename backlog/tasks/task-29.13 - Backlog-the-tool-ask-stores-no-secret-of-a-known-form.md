---
id: TASK-29.13
title: 'Backlog: the tool ask stores no secret of a known form'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-30T20:02:29Z'
updated_date: '2026-12-30T20:36:53Z'
field_updated_at:
  content: '2026-12-30T20:36:53.226Z'
  status: '2026-12-30T20:36:53.226Z'
labels:
  - backlog
  - security
dependencies: []
references:
  - internal/backlog/ask.go
  - docs/admin/security-review.md
  - docs/threat-model.md
modified_files:
  - internal/backlog/ask.go
  - internal/backlog/note_test.go
  - internal/backlog/README.md
  - docs/admin/security-review.md
  - docs/threat-model.md
parent_task_id: TASK-29
priority: medium
type: bug
ordinal: 181000
workflow_history:
  - at: '2026-12-30T20:02:30Z'
    status: In Progress
  - at: '2026-12-30T20:36:53Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent can repeat a password or a key that it saw in the question or the reason of the tool `ask`. `note` and `propose` remove known forms of secrets before they store a text, `ask` does not, so the secret would stay in the backlog, where people and later runs read it. Seen in TASK-45 [Warning about typed secrets] and TASK-21.24 [Review of the general pipeline]. Control 4 of the security review holds on the pilot only because no tool is approved there.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A made-up secret in the question and in the reason of `ask` is not stored, shown by a test that fails on the old code
- [x] #2 The search for the same request uses the cleaned question, so asking again with the same secret finds the answer
- [x] #3 The security review and the threat model no longer name this gap, and say from which version on it is closed
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. A test in internal/backlog that asks with a made-up token in both texts, and asks again after the answer. It fails on the old code.
2. AskAsAgent removes known forms with redact.Text from both texts, first, because that can make a text longer. The check of the length and the search for the same request then see the cleaned text.
3. Security review (control 4), threat model (T30) and the README of internal/backlog.
4. make backlog-test, then make check and a draft pull request. The pilot is not touched.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
The new test TestAskWithoutSecrets failed on the old code with the made-up token in the stored question, and passes with the repair. Only secrets of a known form are removed, as for note and propose. The tool was not approved on the pilot, and the pilot was not touched.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The tool ask removes secrets of a known form from the question and the reason before the check of the length, the search for the same request and the storage. TestAskWithoutSecrets shows it and failed on the old code. The security review and the threat model name the repair, and say that the pilot gets it with its next update. The quick checks, backlog-test, dev-e2e and bugfix-test passed on 05d9db82. Not covered: secrets without a known form, and requests stored before.
<!-- SECTION:FINAL_SUMMARY:END -->

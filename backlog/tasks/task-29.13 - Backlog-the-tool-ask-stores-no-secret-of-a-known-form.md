---
id: TASK-29.13
title: 'Backlog: the tool ask stores no secret of a known form'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-30T20:02:29Z'
updated_date: '2026-12-30T20:06:33Z'
field_updated_at:
  content: '2026-12-30T20:06:33.935Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent can repeat a password or a key that it saw in the question or the reason of the tool `ask`. `note` and `propose` remove known forms of secrets before they store a text, `ask` does not, so the secret would stay in the backlog, where people and later runs read it. Seen in TASK-45 [Warning about typed secrets] and TASK-21.24 [Review of the general pipeline]. Control 4 of the security review holds on the pilot only because no tool is approved there.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A made-up secret in the question and in the reason of `ask` is not stored, shown by a test that fails on the old code
- [ ] #2 The search for the same request uses the cleaned question, so asking again with the same secret finds the answer
- [ ] #3 The security review and the threat model no longer name this gap, and say from which version on it is closed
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

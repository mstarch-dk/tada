---
id: TASK-48.1
title: 'OpenScale: terms, proposed ADR and questions to the provider'
status: Done
assignee: []
created_date: '2026-12-26T11:58:11Z'
updated_date: '2026-12-26T11:59:21Z'
field_updated_at:
  status: '2026-12-26T11:59:21.298Z'
  content: '2026-12-26T11:59:21.298Z'
labels:
  - phase-2
milestone: m-2
dependencies: []
parent_task_id: TASK-48
priority: medium
type: docs
ordinal: 126000
workflow_history:
  - at: '2026-12-26T11:58:12Z'
    status: To Do
  - at: '2026-12-26T11:58:15Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T11:59:21Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0004 lets code go only to approved providers with an accepted data processing agreement. None was found for OpenScale, nor its region or the names of its serving partners.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 provider-terms.md says what the pages of OpenScale say, with date and links, and what was not found
- [x] #2 A proposed ADR names the conditions under which OpenScale is approved
- [x] #3 The questions to OpenScale are written so that the owner can send them
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Text for hello@openscale.so, for the owner to send:

Subject: Data processing questions before we use your API

Hello,

we would like to use DeepSeek V4.1 Flash through your API for coding agents that work on private source code, with Private + ZDR on. Before that we need five answers:

1. Do you offer a data processing agreement under the GDPR, and how do we accept it?
2. In which countries are requests processed, and can this be limited to the EU?
3. Who are your serving partners and other subprocessors, and which of them serves DeepSeek V4.1 Flash?
4. Section 5 of your privacy policy says that no content is kept where a model runs. Section 4 says that the policies of the model providers govern it. Which one holds?
5. How can we see which version of a model answered a request? Does hugging_face_id in /v1/models always name the version that is running?

Thank you.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0048 is proposed, provider-terms.md has the terms of OpenScale, and the questions are written. Nothing was sent. The clauses with a check mark were read twice, the others once.
<!-- SECTION:FINAL_SUMMARY:END -->

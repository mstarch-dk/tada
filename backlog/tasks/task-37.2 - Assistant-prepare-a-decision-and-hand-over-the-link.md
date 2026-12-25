---
id: TASK-37.2
title: 'Assistant: prepare a decision and hand over the link'
status: To Do
assignee: []
created_date: '2026-12-25T08:40:37Z'
labels:
  - assistants
  - mcp
dependencies:
  - TASK-37.1
references:
  - cmd/tada/mcp.go
  - web/src/release.tsx
  - proto/tada/v1/release.proto
  - docs/threat-model.md
parent_task_id: TASK-37
priority: medium
type: feature
ordinal: 120000
workflow_history:
  - at: '2026-12-25T08:40:37Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
After a conversation about what to release, the person has to find the same items again on the page. The assistant can do that part: it asks for the preview of the release, says what is missing, and gives the address of the page with the items chosen. The page of the release takes the items from its address already.

The decision itself never happens in the conversation. A model that reads texts of strangers can be misled, so its "the person said yes" proves nothing. The page has to show everything that counts, because the link may come from a misled assistant.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A tool says for chosen items or an epic what cannot be released and why, which requests are open or foreseen, and what holds up the start, and gives the address of the page with these items
- [ ] #2 The tools that read a run, a plan or a request give the address of the page where the person decides about it
- [ ] #3 No tool releases, approves or answers, and opening the address changes nothing until the person clicks, shown by a test
- [ ] #4 An address with hostile or unknown item numbers does no harm: the page shows them only as text, shown by a test
- [ ] #5 docs/assistants.md, the guide and threat T32 describe this, also that a link can come from a misled assistant
<!-- AC:END -->

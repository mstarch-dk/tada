---
id: TASK-48.2
title: 'OpenScale: adapter in model-gateway, closed until approved'
status: Done
assignee: []
created_date: '2026-12-26T11:58:12Z'
updated_date: '2026-12-26T12:05:00Z'
field_updated_at:
  status: '2026-12-26T12:05:00.516Z'
  content: '2026-12-26T12:05:00.516Z'
labels:
  - phase-2
milestone: m-2
dependencies:
  - TASK-48.1
parent_task_id: TASK-48
priority: medium
type: feature
ordinal: 127000
workflow_history:
  - at: '2026-12-26T11:58:12Z'
    status: To Do
  - at: '2026-12-26T11:59:21Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T12:05:00Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
With stand-ins only. The route has no data level, so that a key that is there by mistake opens nothing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 DeepSeek V4.1 Flash works through the gateway against a stand-in: thinking sent back, calls of tools, cut answers, cost with cached tokens
- [x] #2 A run with it is refused at every data level before it costs anything, also when there is a key
- [x] #3 What is sent to Mistral is the same as before
- [x] #4 A test shows two models of one provider side by side
- [x] #5 An account without credit does not count against the model
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Chat completions instead of the Messages format of OpenScale: its page does not say how thinking comes back, what is_error does, and whether max_tokens includes the thinking. max_completion_tokens does, for every model.

Seen met: #1 TestToOpenScale, TestFromOpenScale, TestSameRun, TestCutOffCall, TestProviders. #2 TestNotApproved. #3 TestToMistral and TestFromMistral, unchanged. #4 TestProviders with stub-model and stub-model-2. #5 the rule provider-access has status 402 already (failures_test.go).

Not seen: OpenScale itself. Before the first real run, a test by hand has to show that a silent request of several minutes survives Cloudflare in front of OpenScale. If not, the adapter must stream.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
DeepSeek V4.1 Flash works through the gateway against stand-ins, and is closed at every data level until ADR-0048 is accepted. OpenScale itself was never asked.
<!-- SECTION:FINAL_SUMMARY:END -->

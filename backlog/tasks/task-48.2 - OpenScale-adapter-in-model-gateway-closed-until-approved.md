---
id: TASK-48.2
title: 'OpenScale: adapter in model-gateway, closed until approved'
status: In Progress
assignee: []
created_date: '2026-12-26T11:58:12Z'
updated_date: '2026-12-26T11:59:21Z'
field_updated_at:
  status: '2026-12-26T11:59:21.962Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
With stand-ins only. The route has no data level, so that a key that is there by mistake opens nothing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 DeepSeek V4.1 Flash works through the gateway against a stand-in: thinking sent back, calls of tools, cut answers, cost with cached tokens
- [ ] #2 A run with it is refused at every data level before it costs anything, also when there is a key
- [ ] #3 What is sent to Mistral is the same as before
- [ ] #4 A test shows two models of one provider side by side
- [ ] #5 An account without credit does not count against the model
<!-- AC:END -->

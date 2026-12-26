---
id: TASK-48
title: 'OpenScale: one provider with several models, measured by version (epic)'
status: In Progress
assignee: []
created_date: '2026-12-26T11:58:11Z'
updated_date: '2026-12-26T11:58:15Z'
field_updated_at:
  status: '2026-12-26T11:58:15.142Z'
labels:
  - phase-2
milestone: m-2
dependencies: []
priority: medium
type: feature
ordinal: 125000
workflow_history:
  - at: '2026-12-26T11:58:11Z'
    status: To Do
  - at: '2026-12-26T11:58:15Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
OpenScale sells open models of several makers behind one API and one key, for a fraction of the price of the models in use. tada has one model per provider so far, and its results know only the name of a model. At OpenScale the model behind a name also changes: on 2026-12-15 deepseek/deepseek-v4.1-flash moved to version 1214, and the score of its maker on Terminal-Bench went from 39 to 61.

Decided by the owner on 2026-12-26: DeepSeek V4.1 Flash is the only model at the start; each version has its own row in the scoreboard; everything is built now, but no real key is used until OpenScale has answered about the data terms.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has decided from the answers of OpenScale whether its models may see code
- [ ] #2 If so: a real run with DeepSeek V4.1 Flash ended with a change, and the scoreboard shows its provider and version
- [ ] #3 A second model of OpenScale needs one entry in the gateway and one family, and no migration
<!-- AC:END -->

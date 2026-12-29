---
id: TASK-63.8
title: 'Providers: environment and readiness report for sharpquill'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:32Z'
labels:
  - languages
  - environment
dependencies:
  - TASK-63.6
references:
  - docs/research/language-providers.md
  - docs/readiness/market-radar.md
parent_task_id: TASK-63
priority: medium
type: feature
ordinal: 173000
workflow_history:
  - at: '2026-12-29T19:46:35Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The second real repository, and the first with several applications. CI of sharpquill checks more than build, lint and tests: a minimum of coverage, an audit of packages and four Docker images. A change that is green in tada can then be red on GitHub, and nobody is told beforehand. That is so for every product.

Its web applications share code in src/frontend/layers, whose tests run in both. Login, tokens and permissions are a large part of the code, and belong to R5. The rule for migrations covers the whole project src/backend/migrations.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 definitions/environments has sharpquill with backend, both web applications and Postgres, and what ADR-0006 refuses there is in definitions/refused-files
- [ ] #2 The readiness report says ready, or names known failures that the owner accepts
- [ ] #3 The report of a product names the required checks on GitHub that the environment does not cover, and the approver can see them
- [ ] #4 Memory and time are known, and the limits let a second run work beside it, or the document says that it cannot
<!-- AC:END -->

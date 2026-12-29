---
id: TASK-63.9
title: 'Providers: connect sharpquill to the pilot'
status: To Do
assignee: []
created_date: '2026-12-29T19:46:35Z'
updated_date: '2026-12-29T19:47:08Z'
field_updated_at:
  content: '2026-12-29T19:47:08.704Z'
labels:
  - languages
  - pilot
dependencies:
  - TASK-63.7
  - TASK-63.8
  - TASK-21.24
  - TASK-21.38
references:
  - docs/research/language-providers.md
  - docs/admin/repositories.md
  - docs/admin/security-review.md
parent_task_id: TASK-63
priority: medium
type: task
ordinal: 174000
workflow_history:
  - at: '2026-12-29T19:46:37Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
docs/admin/repositories.md has the steps. On 2026-12-29, main of sharpquill had an older branch protection with four required checks (Test Backend, Frontend web, Frontend admin, Security scans), and no ruleset, which is what tada sets and compares. Each action here opens access or changes a server or a public repository, so each needs its own yes of the owner: the rules on GitHub, the access of the app, the data level, a real model in the general pipeline, and the update of the servers. No earlier yes covers sharpquill.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 GitHub enforces the rules on sharpquill, and an attempt of the app to merge, to push to main and to change a workflow was refused
- [ ] #2 The pilot runs a version with the .NET provider, its proof passed, and the snapshot of sharpquill is there
- [ ] #3 The owner has given a yes of their own to runs on sharpquill, with models, data level and review policy
- [ ] #4 docs/admin/repositories.md is right for a project with several languages
<!-- AC:END -->

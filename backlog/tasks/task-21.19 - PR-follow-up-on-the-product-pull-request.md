---
id: TASK-21.19
title: PR follow-up on the product pull request
status: To Do
assignee: []
created_date: '2026-12-22T07:39:39Z'
updated_date: '2026-12-22T21:08:20Z'
field_updated_at:
  content: '2026-12-22T21:08:20.091Z'
labels:
  - phase-2
  - tools
  - pilot
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-12.20
references:
  - plans/01-platform-plan-v3.md
  - internal/promotion/README.md
  - docs/threat-model.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67190
workflow_history:
  - at: '2026-12-22T07:39:39Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
When CI of the product fails or a reviewer comments on the promotion pull request, a person has to start over today. Plan v3 section 6.4 lets the agent answer, with a retry cap. On the pilot nothing may connect to integrations, so it polls instead of using webhooks. Comments are untrusted text (T01).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 integrations notices a failed check or a review comment of a maintainer on a promotion pull request, without an inbound connection
- [ ] #2 Comments of others are ignored, and comment text reaches the agent only as data
- [ ] #3 An agent step answers and its change passes the gates again; in manual a person approves the new tree, otherwise the pull request is updated
- [ ] #4 After the retry cap the work item goes to a person
- [ ] #5 A repeated round does nothing twice, shown in make promotion-test
- [ ] #6 After the owner's yes, it runs on the pilot
<!-- AC:END -->

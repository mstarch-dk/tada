---
id: TASK-21.19
title: PR follow-up on the product pull request
status: To Do
assignee: []
created_date: '2026-12-22T07:39:39Z'
updated_date: '2026-12-23T20:38:52Z'
field_updated_at:
  content: '2026-12-23T20:38:52.561Z'
labels:
  - phase-2
  - tools
  - pilot
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-12.20
  - TASK-30.2
references:
  - plans/01-platform-plan-v3.md
  - internal/promotion/README.md
  - docs/threat-model.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67190
workflow_history:
  - at: '2026-12-22T07:39:39Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
When CI of the product fails or a reviewer comments on a pull request, a person has to start over today. ADR-0040 makes the pull request the place where a person decides, so a comment there is an instruction to tada to improve it, and closing is the rejection. Several pull requests are open at once (30.2). On the pilot nothing may connect to integrations, so it polls instead of using webhooks. Comments are untrusted text (T01).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 integrations notices a failed check or a comment of somebody with write access on each open pull request of tada, without an inbound connection
- [ ] #2 Comments of others are ignored, and comment text reaches the agent only as data
- [ ] #3 An agent step answers and its change passes the gates and the reviewer again; in manual a person approves the new tree, otherwise the pull request is updated, and a commit by a person on the branch is never lost
- [ ] #4 A closed pull request ends the work on it, and is not opened again by tada
- [ ] #5 After the last try the pull request becomes a draft that says what failed, or the item goes to a person (30.3)
- [ ] #6 A repeated round does nothing twice, shown in make promotion-test
- [ ] #7 The threat model covers the comments, and after the owner's yes it runs on the pilot
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: changed for several open pull requests, closing as rejection, and drafts (ADR-0040).
<!-- SECTION:NOTES:END -->

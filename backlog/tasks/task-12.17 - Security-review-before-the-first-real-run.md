---
id: TASK-12.17
title: Security review before the first real run
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-24T13:25:55Z'
field_updated_at:
  content: '2026-12-24T13:25:55.960Z'
labels:
  - phase-1
  - security
  - review
milestone: m-1
dependencies:
  - TASK-12.14
  - TASK-12.15
  - TASK-12.16
  - TASK-12.19
  - TASK-2
  - TASK-3
  - TASK-4
  - TASK-9
  - TASK-10
  - TASK-12.20
references:
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: task
ordinal: 58000
workflow_history:
  - at: '2026-12-24T13:25:55Z'
    checked: {ac: [3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The threat model names eleven minimum controls; if one is missing, only fixture repositories may be used. Each is built in another task, so somebody has to check them together, on the servers that will be used.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each minimum control in docs/threat-model.md is checked off with a link to its test or to a recorded exception of the owner
- [ ] #2 The canary test passes on the pilot servers, also for recorded data, logs and traces
- [x] #3 The prompt injection fixtures pass with a fake agent that obeys
- [x] #4 The list of secrets that CI of market-radar can reach was checked again and is empty
- [ ] #5 The threat model is updated to what was built, and open items have a task
- [ ] #6 The owner has approved the first real run
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-24, criterion 3: TestMaliciousIssue, TestMaliciousBacklog, TestMaliciousSpecification and TestMaliciousRework passed in make bugfix-test on main at 66db1da, with fake agents that obey the text.

2026-12-24, criterion 4: read with the GitHub API, market-radar has no secrets of Actions or Dependabot, no variables, no environments and no deploy keys. Its owner is a personal account, so there are no secrets of an organisation. The three workflows name no secret; only release.yml has a token that can write (contents).
<!-- SECTION:NOTES:END -->

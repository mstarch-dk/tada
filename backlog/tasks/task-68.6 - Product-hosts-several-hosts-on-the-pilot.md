---
id: TASK-68.6
title: 'Product hosts: several hosts on the pilot'
status: To Do
assignee: []
created_date: '2027-01-01T17:51:03Z'
labels:
  - product-hosts
dependencies:
  - TASK-68.5
references:
  - docs/research/product-hosts.md
  - deploy/pilot/README.md
parent_task_id: TASK-68
priority: medium
type: feature
ordinal: 193000
workflow_history:
  - at: '2027-01-01T17:51:09Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
On the pilot, integrations can reach only the addresses of GitHub. The secret, the timer and two alerts are named after it. Each further host needs a way out, a secret, a check and an alert. Each action on the servers needs a yes of the owner.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 integrations reaches the hosts in the configuration and nothing else on the internet
- [ ] #2 Each host has its own credential, and only integrations can read it
- [ ] #3 An alert names the host that cannot be used, and one host that is down does not hide another
- [ ] #4 make pilot-test shows it with two hosts
- [ ] #5 A runbook says how to add, change and revoke the credential of a host
<!-- AC:END -->

---
id: TASK-12.22
title: Rehearsal on the pilot with a test repository and made-up secrets
status: To Do
assignee: []
created_date: '2026-12-26T11:02:27Z'
updated_date: '2026-12-26T11:35:33Z'
field_updated_at:
  content: '2026-12-26T11:35:33.256Z'
labels:
  - security
  - pilot
milestone: m-1
dependencies: []
references:
  - docs/admin/security-review.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: task
ordinal: 125000
workflow_history:
  - at: '2026-12-26T11:02:28Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threats T07, T11, T13, T20 and T29. No run of an agent has worked on the pilot servers yet, so the leak test, the gates, the approval and the stop were shown only on a developer's machine. The canary test of make dev-e2e cannot run on the pilot: its model gateway only allows real models, and the test needs the passwords of the administrators of the database and the object storage. The pilot has only one environment that its image can use for a repository on GitHub, and that is market-radar, which must wait for the security review. So a small test repository needs an environment of its own first. One rehearsal can show criterion 2 of TASK-12.17 [Security review] and criterion 3 of TASK-12.20 [Integrations on the pilot]. The pilot keeps no traces, so there is nothing to search there. Each step on the servers needs the yes of the owner.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A public test repository on GitHub that holds nothing of value has an environment in definitions/environments and is registered on the pilot
- [ ] #2 An agent with a real model saw made-up secrets in an environment variable and in the output of a tool, and the searches of docs/admin/security-review.md find them in no table, history, object or log, while the control words are found
- [ ] #3 A person approved the change, and it became a pull request on the test repository whose merge tada recorded
- [ ] #4 A test in the change that prints its environment shows no secret in the log of GitHub Actions
- [ ] #5 The stop command of docs/runbooks/stop-runs.md ended a run on the pilot, and the runbook says so
- [ ] #6 Afterwards the data level of the test repository is none, and the result with its cost is in TASK-12.17
- [ ] #7 tada-bot/restore-test on the Forgejo of the pilot is deleted after a look at its content, once the test repository is there with its content and rules and without a difference; ProtectionDiffers has ended, and TASK-12.16 says so
- [ ] #8 The notes and runbooks for a test restore name the test repository in place of restore-test, and it stays on the pilot
<!-- AC:END -->

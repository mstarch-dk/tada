---
id: TASK-56
title: Knowledge that outlives a run (epic)
status: In Progress
assignee: []
created_date: '2026-12-28T16:09:00Z'
updated_date: '2027-01-01T15:38:35Z'
field_updated_at:
  status: '2026-12-31T13:42:51.227Z'
  content: '2027-01-01T15:38:35.872Z'
labels:
  - epic
  - research
dependencies: []
references:
  - docs/research/agent-orchestration.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
priority: medium
type: feature
workflow_history:
  - at: '2026-12-28T16:20:54Z'
    status: To Do
  - at: '2026-12-31T13:42:51Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A later run should know what an earlier one learned. What an agent wrote reaches it only when a person had the chance to read it, and always as an unchecked claim. Epic A of docs/research/agent-orchestration.md, which has the evidence and how sure it is.

The owner decided on 2026-12-31 that nobody accepts notes one by one: the pull request shows the closing note, and the merge passes it on.

Order:
- TASK-56.1 [The merge passes notes on] and TASK-56.3 [Why the last run failed] do not depend on each other. Each is useful alone.
- TASK-56.2 [Notes on the page Waiting for me] was declined by the owner on 2027-01-01 and is in the archive. It was written for notes that wait for a yes, and since the decision above none waits. The commands tada note list, hide and unhide are enough to look at notes and hide them.
- TASK-56.4 [Measure whether it helps] decides whether to go on, and needs real runs. It matters more since the merge passes notes on.
- TASK-56.5 [Rules from repeated mistakes] comes last, and only if mistakes come back.

Not in this epic: a vector database, memory that agents write without anybody seeing it, and general notes about a repository.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each feature is a sub-task that is done, or declined with a reason
- [ ] #2 The owner's decision is recorded, and the ADR says what holds
- [ ] #3 Knowledge from a change that went out without an approval in tada reaches a later run, and only after a person merged a pull request that showed its text
<!-- AC:END -->

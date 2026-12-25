---
id: TASK-37.1
title: 'Assistant: read runs, plans, changes and requests'
status: To Do
assignee: []
created_date: '2026-12-25T08:40:36Z'
labels:
  - assistants
  - mcp
dependencies: []
references:
  - cmd/tada/mcp.go
  - internal/auth/check.go
  - docs/assistants.md
  - docs/threat-model.md
parent_task_id: TASK-37
priority: medium
type: feature
ordinal: 119000
workflow_history:
  - at: '2026-12-25T08:40:36Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The ten tools of `tada mcp` cover only the backlog. To answer "what waits for me?" or "why did this run fail?", an assistant has to use the command line or give up. The rights are there already: the action See, which an assistant has, covers the status, runs, gate evidence, changes, plans and requests. Only the tools are missing.

The answers now contain more text by agents, such as summaries and differences, and can be long. They need the same mark as data as the texts of the backlog. The server is called tada-backlog today, and its instructions speak only of the backlog.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Tools read the status, the list of runs, one run, one change with the results of its gates, one plan, and the open requests
- [ ] #2 From the tools alone, an assistant can say what waits for its person and why
- [ ] #3 An assistant gets no new action, and transcripts stay refused, shown by a test
- [ ] #4 Every answer is marked as data, also the difference and the texts of agents; an answer that is too long is cut and says so
- [ ] #5 docs/assistants.md, the guide, the instructions for assistants and threat T32 describe the new tools
<!-- AC:END -->

---
id: TASK-37.3
title: 'Assistant: ready-made conversations as MCP prompts'
status: To Do
assignee: []
created_date: '2026-12-25T08:40:37Z'
labels:
  - assistants
  - mcp
dependencies:
  - TASK-37.1
  - TASK-37.2
references:
  - cmd/tada/mcp.go
  - cmd/tada/agent-instructions.md
  - docs/assistants.md
parent_task_id: TASK-37
priority: low
type: enhancement
ordinal: 121000
workflow_history:
  - at: '2026-12-25T08:40:37Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A person has to know what to ask, and an assistant has to find out by itself which tools belong together. MCP has prompts for this: the server offers them by name, and a client can show them as commands. Then a person can begin the usual conversations without a description of tada.

Check first how Claude Code shows the prompts of a server, and whether they are worth it compared with a better text of the instructions.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `tada mcp` offers prompts for: what waits for me, write a good item, prepare the release of the evening, go through a change
- [ ] #2 A prompt has only fixed text of tada and the arguments of the person, and never a text from the backlog, a run or a change
- [ ] #3 Each prompt was tried once with a real assistant, and the notes say what it did
- [ ] #4 The instructions for assistants describe the same ways of working for a client without prompts
- [ ] #5 docs/assistants.md lists the prompts
<!-- AC:END -->

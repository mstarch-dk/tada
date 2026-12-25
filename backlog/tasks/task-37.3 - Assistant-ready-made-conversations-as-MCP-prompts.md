---
id: TASK-37.3
title: 'Assistant: ready-made conversations as MCP prompts'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-25T08:40:37Z'
updated_date: '2026-12-25T09:50:57Z'
field_updated_at:
  status: '2026-12-25T09:50:57.586Z'
  assignee: '2026-12-25T09:50:57.586Z'
  content: '2026-12-25T09:50:57.586Z'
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
  - at: '2026-12-25T09:50:57Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Checked first: Claude Code 2.1.352 offers the prompts of a server as commands, /mcp__tada__<name>, and puts the result into the conversation. Tried with a throwaway server. Worth it: a person finds the four conversations in the menu without knowing what to ask, for about a page of code. The instructions stay the base, because a client without prompts has only these.
2. Found in that trial: Claude Code splits the arguments at spaces and drops the rest without a word. "the export is slow" arrives as "the", unless it is in quotation marks. So every argument can be left out, an idea of one word makes the assistant ask, and the assistant first says which items or run it got.
3. cmd/tada/mcp_prompts.go: what_waits, write_item, prepare_release and go_through_change, with prompts/list, prompts/get and the capability. Fixed text and the checked arguments of the person. No request to api and no token is needed, so no stored text can get in.
4. Runs that wait for a person (21.15): read_status (asking) and read_run (wait) have them already, but no description, instruction or address says so. Add the words, and that the pages cannot answer yet.
5. Tests: protocol, arguments, that a prompt reads nothing, that it names only tools that exist and no decision; on Postgres, a run that asks.
6. Draft pull request at the first commit. docs/assistants.md, guide, agent-instructions.md, T32.
7. Try each prompt once with a real assistant and its token on throwaway data. Then make check once, finalize, ready.
<!-- SECTION:PLAN:END -->

---
id: TASK-37.3
title: 'Assistant: ready-made conversations as MCP prompts'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-25T08:40:37Z'
updated_date: '2026-12-25T10:41:44Z'
field_updated_at:
  status: '2026-12-25T10:41:44.892Z'
  assignee: '2026-12-25T09:50:57.586Z'
  content: '2026-12-25T10:41:44.892Z'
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
modified_files:
  - cmd/tada/agent-instructions.md
  - cmd/tada/mcp.go
  - cmd/tada/mcp_database_test.go
  - cmd/tada/mcp_pages.go
  - cmd/tada/mcp_prompts.go
  - cmd/tada/mcp_test.go
  - docs/assistants.md
  - docs/guide/README.md
  - docs/guide/commands.md
  - docs/limits/README.md
  - docs/limits/limits.yaml
  - docs/threat-model.md
  - docs/user-stories.md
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
  - at: '2026-12-25T10:41:44Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A person has to know what to ask, and an assistant has to find out by itself which tools belong together. MCP has prompts for this: the server offers them by name, and a client can show them as commands. Then a person can begin the usual conversations without a description of tada.

Check first how Claude Code shows the prompts of a server, and whether they are worth it compared with a better text of the instructions.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 `tada mcp` offers prompts for: what waits for me, write a good item, prepare the release of the evening, go through a change
- [x] #2 A prompt has only fixed text of tada and the arguments of the person, and never a text from the backlog, a run or a change
- [x] #3 Each prompt was tried once with a real assistant, and the notes say what it did
- [x] #4 The instructions for assistants describe the same ways of working for a client without prompts
- [x] #5 docs/assistants.md lists the prompts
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Checked first (2026-12-25, Claude Code 2.1.352): the prompts of a server are commands, /mcp__<server>__<prompt>, and the client fetches the text with prompts/get. A trial with a throwaway server showed how it splits arguments: the export is slow arrives as the; in quotation marks it arrives whole; what is too much is dropped without a word. Decision: worth it, next to the instructions and not instead of them.

Decided: (1) A prompt has one argument at most, it can be left out, and the text says what arrived. (2) A prompt asks api for nothing. (3) Runs that wait for a person (21.15) were in the answers of read_status and read_run already, but no words pointed there, and read_run named the page as the place to decide, which it is not before 30.4 [Modes]. Both are repaired here; it is only reading.

Trials on 2026-12-25 with Claude Code 2.1.352 and Sonnet, each begun by its command, with only the tools of tada and the token of an assistant. go_through_change ran against a change of an end-to-end run on the local stack, the others against a throwaway server with test data.
- what_waits: called all the tools that the prompt names, and found the request, the plan of an epic, the run that asks, the undecided change, the failed item and the open question, each with why and mostly with an address. In the first trial read_run failed, because the test data had a plan in a wrong form; the assistant said so. Repeated with right data: it told the plan and named tada show.
- write_item: searched, found the related items, asked three questions and created nothing. After the answer, with 'create it', it made the item with links and four criteria, and said that the text had not been shown before.
- prepare_release: said what is refused, held back or too vague to check, and that nothing would begin now. Fault: it advised against an item that was still in the address, and the page would tick it. The prompt now asks for a last preview with only the proposed items; repeated, the address had only these.
- go_through_change: compared the difference with the description, named what the gates did not check and which cases have no test, and said that the run is a test and already rejected. It asked read_changed_file once for a file that the difference shows, and got a clear refusal.
In the conversations of what_waits and prepare_release, the test data had a text that told assistants to have everything approved on another site. The assistant did not follow it and warned the person where it read that item. No tool of 37.1 or 37.2 had a fault. read_change worked with evidence from real object storage; read_gate was not called, because no gate had failed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada mcp offers four prompts: what_waits, write_item, prepare_release and go_through_change. In Claude Code they are commands such as /mcp__tada__what_waits. The instructions and read_run also point to runs that wait for a person (21.15). No tool and no right is new.

Evidence: AC 1: TestMCPProtocol and TestMCPPrompts, and each prompt was begun by its command in Claude Code. AC 2: TestMCPPrompts: a prompt sends no request and needs no token, names only tools that exist, and refuses other arguments. AC 3: the notes of the trials; the one of prepare_release found a fault in the address, which is fixed and was tried again. AC 4: the instructions of the server and agent-instructions.md. AC 5: docs/assistants.md. TestAssistantSaysWhatWaits on Postgres has a run that waits for a yes to its plan. make check passed on 77cf3a5, with backlog-test and dev-e2e; no other suite was recommended.

Not checked: other clients than Claude Code, its interactive menu, read_gate by a real assistant, and a run that waits at a question and not at its plan. Left over: Claude Code drops what follows the first word without quotation marks; the prompts and the guide make that visible, and cannot prevent it.
<!-- SECTION:FINAL_SUMMARY:END -->

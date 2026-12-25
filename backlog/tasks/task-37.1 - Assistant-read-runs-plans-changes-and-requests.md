---
id: TASK-37.1
title: 'Assistant: read runs, plans, changes and requests'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-25T08:40:36Z'
updated_date: '2026-12-25T09:12:16Z'
field_updated_at:
  status: '2026-12-25T09:12:16.074Z'
  assignee: '2026-12-25T08:59:40.127Z'
  content: '2026-12-25T09:12:16.074Z'
labels:
  - assistants
  - mcp
dependencies: []
references:
  - cmd/tada/mcp.go
  - internal/auth/check.go
  - docs/assistants.md
  - docs/threat-model.md
modified_files:
  - cmd/tada/agent-instructions.md
  - cmd/tada/item_database_test.go
  - cmd/tada/mcp.go
  - cmd/tada/mcp_cut.go
  - cmd/tada/mcp_database_test.go
  - cmd/tada/mcp_test.go
  - docs/assistants.md
  - docs/guide/README.md
  - docs/guide/commands.md
  - docs/limits/README.md
  - docs/limits/limits.yaml
  - docs/threat-model.md
  - docs/user-stories.md
  - internal/auth/assistants_test.go
parent_task_id: TASK-37
priority: medium
type: feature
ordinal: 119000
workflow_history:
  - at: '2026-12-25T08:40:36Z'
    status: To Do
  - at: '2026-12-25T08:59:40Z'
    from: To Do
    status: In Progress
  - at: '2026-12-25T09:12:16Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The ten tools of `tada mcp` cover only the backlog. To answer "what waits for me?" or "why did this run fail?", an assistant has to use the command line or give up. The rights are there already: the action See, which an assistant has, covers the status, runs, gate evidence, changes, plans and requests. Only the tools are missing.

The answers now contain more text by agents, such as summaries and differences, and can be long. They need the same mark as data as the texts of the backlog. The server is called tada-backlog today, and its instructions speak only of the backlog.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Tools read the status, the list of runs, one run, one change with the results of its gates, one plan, and the open requests
- [x] #2 From the tools alone, an assistant can say what waits for its person and why
- [x] #3 An assistant gets no new action, and transcripts stay refused, shown by a test
- [x] #4 Every answer is marked as data, also the difference and the texts of agents; an answer that is too long is cut and says so
- [x] #5 docs/assistants.md, the guide, the instructions for assistants and threat T32 describe the new tools
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. cmd/tada/mcp.go: a call gets a client for each service that it needs, with the token of the assistant. New read-only tools: read_status, list_runs, read_run, read_gate (evidence of a gate), read_change, read_changed_file (what the difference does not show), read_plan, list_requests. They only translate to the RPCs that already need See.
2. Every answer goes through asData, whose mark and words no longer speak only of the backlog. An answer over 48,000 characters is cut there, for all tools: the longest texts lose their middle first, then lists their end, each place says so, and so does the line above the mark. The JSON stays valid. Reason: Claude Code moves an answer over 50,000 characters out of the conversation into a file.
3. The server is called tada, and its instructions say how to find out what waits for a person and why. "Waits" follows the rule of the pages (web/src/plan.ts).
4. Tests: a hostile and long difference, cut; the tools with a stand-in api; on Postgres, what waits for a person from the tools alone, refused actions and the refused transcript. assistantMay does not change.
5. Draft pull request at the first commit. Then docs/assistants.md, docs/guide/, cmd/tada/agent-instructions.md, threat T32, docs/limits, user stories. No diagram: no service, connection or right is new.
6. make check once, finalize the task, mark the pull request ready.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decided: (1) The limit of 48,000 characters counts for all tools of tada mcp, also the ten that were there. Claude Code moves an answer over 50,000 characters into a file. A cut text must not be written back, and the instructions and each cut answer say so. (2) read_gate and read_changed_file are tools of their own, because "why did it fail?" needs what the gate stored, and a difference can leave files out. A file that is not text is refused with a pointer to the page. (3) The server is called tada. (4) No diagram changed: no service, connection, credential or right is new. (5) Error messages of a tool are not in the mark, as before: they are words of tada.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada mcp has eight more tools, which only read: list_requests, read_plan, read_status, list_runs, read_run, read_gate, read_change and read_changed_file. assistantMay did not change.

Evidence: AC 1 and 2: TestAssistantSaysWhatWaits on Postgres finds an undecided change, a request, a failed run, a plan and a pause, each with its reason, from the tools alone. AC 3: TestAssistantMay names the two actions and the refused transcript; TestAssistantIsRefused tries the transcript and the names of eight missing tools. AC 4: TestMCPTextsOfAgents and TestMCPCut, with a hostile and long difference. AC 5: docs/assistants.md, docs/guide, agent-instructions.md, T32, user stories and docs/limits. make check passed on af0d061, with backlog-test and dev-e2e.

Not checked: a conversation of a real assistant with the new tools, and read_gate and read_change against evidence in real object storage: a stand-in api gave those answers.
<!-- SECTION:FINAL_SUMMARY:END -->

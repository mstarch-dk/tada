---
id: TASK-29.7
title: 'Backlog: agents read the backlog of their repository'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:41Z'
updated_date: '2026-12-23T07:07:35Z'
field_updated_at:
  status: '2026-12-23T07:05:23.124Z'
  assignee: '2026-12-23T07:05:23.124Z'
  content: '2026-12-23T07:07:35.844Z'
labels:
  - backlog
  - mcp
  - security
dependencies:
  - TASK-29.1
  - TASK-21.17
  - TASK-21.26
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: medium
type: feature
ordinal: 80000
workflow_history:
  - at: '2026-12-22T20:42:41Z'
    status: To Do
  - at: '2026-12-23T07:05:23Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent knows the title and text of its item and nothing else: not the purpose, not what was decided before, not what comes next. The backlog is the first real tool behind the gateway of 21.17 [MCP gateway]. It is open how the identity of the run gets from agentgateway to the tools.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Every agent gets its item, the criteria, the parent and the results of what blocked it at the start, marked as data
- [ ] #2 It can search and read released and finished items of its repository; the repository comes from the token and never from the call
- [ ] #3 Items of another repository, drafts and notes that nobody approved cannot be reached, shown in a test
- [ ] #4 Each call is in tool_calls
- [ ] #5 A fixture with a hostile item and a hostile note leads to nothing outside the sandbox
- [ ] #6 The diagrams of services and of the agent run are updated
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. **What agents may read** (`internal/backlog/agent.go`, `db/queries/backlog_agents.sql`): queries of their own, for one repository, with items that are released or done. The text of an item that a run drafted counts only after a person released, started or finished it. Notes and final summaries are left out when a run or tada wrote any of them, until 29.8 brings the approval of a note. The search looks only in what is shown. Everything else gives the same answer as an item that does not exist. Plans, comments, questions and requests are not shown.
2. **At the start:** migration 00028 adds `runs.backlog`: the criteria, the parent and the results of the blockers, copied when a person starts the run, like its title and text. So a later edit changes nothing, and a repeated step gets the same text. It is part of the input `work-item`, inside the same mark, and hidden characters are reported and removed there too.
3. **The server** `cmd/backlog-tools` with `internal/backlogtools`: `backlog/search` and `backlog/read`. A service of its own, because `api` must keep refusing run tokens and mcp-gateway must not judge its own answers. Only agentgateway and mcp-gateway reach it, with its own key. The repository comes only from `X-Tada-Repository`.
4. **Connect:** catalog, implementer, tools in the run token, `ToolToken` and agentgateway in the sandbox, `mcp_config` of OpenHands, scripted agents. A deployment without agentgateway (the pilot) runs its agents without tools and says so in the log.
5. **Deployment:** compose, kind, chart, key, network policies, protected paths, rules of `dev/affected`.
6. **Tests:** `backlog-test` (other repository, drafts, notes, leaks by the search), `mcp-test` with the real agentgateway and `tool_calls`, a hostile item and a hostile note with a scripted agent in a real sandbox, the contract of the executors for OpenHands, `make check`.
7. **Docs:** services, agent run, posters, threat model, ADR-0038, READMEs.
<!-- SECTION:PLAN:END -->

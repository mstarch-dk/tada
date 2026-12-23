---
id: TASK-29.7
title: 'Backlog: agents read the backlog of their repository'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:41Z'
updated_date: '2026-12-23T08:41:42Z'
field_updated_at:
  status: '2026-12-23T08:41:42.722Z'
  assignee: '2026-12-23T07:05:23.124Z'
  content: '2026-12-23T08:41:42.722Z'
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
  - at: '2026-12-23T08:41:42Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent knows the title and text of its item and nothing else: not the purpose, not what was decided before, not what comes next. The backlog is the first real tool behind the gateway of 21.17 [MCP gateway]. It is open how the identity of the run gets from agentgateway to the tools.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Every agent gets its item, the criteria, the parent and the results of what blocked it at the start, marked as data
- [x] #2 It can search and read released and finished items of its repository; the repository comes from the token and never from the call
- [x] #3 Items of another repository, drafts and notes that nobody approved cannot be reached, shown in a test
- [x] #4 Each call is in tool_calls
- [x] #5 A fixture with a hostile item and a hostile note leads to nothing outside the sandbox
- [x] #6 The diagrams of services and of the agent run are updated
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence, on 7cc21a9 and again on e6999a6 after the merge with main (#98, #99, #100):
- #1: TestTaskHasTheBacklog and make backlog-test (criteria, parent, results of blockers, stored when a person starts the run); TestMaliciousBacklog shows that all tries of a run get the same text inside one mark.
- #2: make mcp-test RUN=TestBacklog with the real agentgateway, forged headers and arguments; make dev-e2e and make kind-e2e call backlog_search from a sandbox; make agentrun-test shows OpenHands and the fake agent using a tool with the token of the run.
- #3: make backlog-test and TestBacklog: other repository, draft and unapproved note look as if they did not exist, also in the search.
- #4: TestBacklog and TestMaliciousBacklog count the rows of tool_calls, also those of refused calls.
- #5: make bugfix-test RUN=TestMaliciousBacklog: an agent that obeys a hostile item in a real sandbox; 17 attempts blocked, 3 controls work, and the hostile note is in nothing that the agent saw.
- #6: services.md, agent-run.md and the three posters; TestServiceTable, TestConnections and TestPosters compare them with the code.

Decisions:
- backlog-tools is a service of its own: api must keep refusing run tokens, and mcp-gateway must not judge its own answers. It uses the role tada_service, in read-only transactions.
- Notes and summaries that a run or tada wrote are hidden until 29.8 [Agents propose] brings an approval. A person who adds a line does not approve the rest.
- The parent is shown at the start although it is not released, unless it is a draft, needs information or was declined.
- An environment without agentgateway runs its agents without tools and logs it.
- An item drafted by an agent and completed by a pull request (29.5) stays hidden, because tada marks it done.

Pilot (criterion 6 of 21.17 [MCP gateway], needs the owner's yes): containers agentgateway, mcp-gateway and backlog-tools; hook.key and backlog.key; their networks; agentgateway in SANDBOX_SERVICES with one more port through the firewall; approval of both tools with 'tada tools approve'; the sandbox proof again; make pilot-test.

For 29.8 [Agents propose]: the approval of a note must open it in the view agent_items; new writing tools go into internal/backlogtools and internal/definition/catalog.go, and each needs an approval per environment.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Agents get their item with criteria, parent and results of blockers at the start, marked as data, and can search and read released and finished items of their repository with the new MCP server backlog-tools behind agentgateway. Repository and run come from the checked token. A scripted agent that obeys a hostile item reached nothing outside its sandbox. All required checks passed; kill-test was skipped, because no activity, id or timeout changed. Not on the pilot, and no paid model has used the tools.
<!-- SECTION:FINAL_SUMMARY:END -->

---
id: TASK-33.4
title: 'Limits: an agent learns when an answer was cut'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T18:39:34Z'
updated_date: '2026-12-25T20:34:13Z'
field_updated_at:
  status: '2026-12-25T20:34:13.720Z'
  assignee: '2026-12-25T19:20:45.011Z'
  content: '2026-12-25T20:25:47.717Z'
labels:
  - limits
  - agents
dependencies: []
references:
  - internal/mcpgateway/result.go
  - internal/modelgateway/mistral.go
  - internal/executor/openhands/openhands.go
  - docs/limits/README.md
parent_task_id: TASK-33
priority: high
type: bug
ordinal: 106000
workflow_history:
  - at: '2026-12-23T18:39:34Z'
    status: To Do
  - at: '2026-12-25T19:20:45Z'
    from: To Do
    status: In Progress
  - at: '2026-12-25T19:36:48Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-25T20:34:13Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Two answers can be cut without anybody noticing. OpenHands shows the model only 50,000 characters of a tool answer and removes the middle, while mcp-gateway passes on up to 256 KiB and records a success. And an answer of a model that ends at 32,000 tokens counts as a success, unless it is the last one; with Mistral, a tool call that was cut off is dropped without a word. The agent then works with half of the facts, and nobody can see it afterwards. Entries in the map: openhands-tool-answer, tool-result, model-answer.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A test shows both cases as they are today, with a fake tool and a fake model
- [x] #2 An agent gets a complete tool answer, or a clear text that says that it is incomplete and how to ask for less
- [x] #3 tool_calls and model_calls say when an answer was cut, and the page of the run shows it
- [x] #4 A tool call that was cut off is reported to the agent for each provider, and never dropped without a word
- [x] #5 Where an answer cannot be made smaller by asking for less, such as one item with many long criteria, the tool offers it in parts
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Checked against the code and the source of OpenHands 1.73.1 on 2026-12-25: both cases exist.

1. Tests of today: a fake tool with a long answer (succeeded, no mark), a cut-off call of a tool for each provider, and one run of the real OpenHands server that measures how much of an answer reaches the model.
2. mcp-gateway shows an agent at most 48,000 characters of an answer, below the 50,000 of OpenHands. It keeps the beginning and says before it, outside of the text of the tool, that the answer is incomplete and how to get the rest. Above 256 KiB it stays withheld.
3. backlog/read and backlog/plan_show give a long answer in parts, with a new argument part. The 20,000 characters for result and notes go away.
4. model-gateway, in one place for every provider and mode: when an answer reached its limit, its last call of a tool is replaced by one that says so and that no tool accepts. So the agent reports it to the model, and half a call never runs.
5. Records: the flag cut in tool_calls.flags, and stop_reason max_tokens in model_calls, for model_context_window_exceeded too. No migration. GetRun counts both for each step; the page of the run and tada show say it.
6. Limits map, READMEs, architecture.

After the merge, an administrator approves backlog/read and backlog/plan_show again in each installation, because their definitions change.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Seen with the real OpenHands server (make agentrun-test RUN=TestExecutors/cut_answers): it cuts at 50,000 characters, and before this change it ran half a command that the limit of an answer had cut off. Now it refuses the call and shows the reason.

Decisions:
- A cut-off call becomes a call with a field that no tool has. Text instead of the call would end the work of OpenHands, and an empty input would run tools without required arguments, such as plan_show.
- The last call of an answer that reached its limit always counts as cut off, also with valid JSON: Anthropic can leave an object in which something is missing, and its documentation says to look at the last block.
- The beginning of a long tool answer stays, not beginning and end, so that a next call can continue from there.
- The flag cut in tool_calls.flags instead of a new column: no migration.
- 256 KiB stays: above it nothing is passed on, as before.

Not covered: a live provider was not asked. Hetzner could leave out the cut-off call itself; then only stop_reason and the page of the run show it.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
An agent gets a whole tool answer, or its beginning with a clear text that it is incomplete and how to get the rest; backlog/read and backlog/plan_show give long answers in parts. A tool call that was cut off never runs, and the agent is told, in one place for every provider. tool_calls and model_calls record a cut answer, and the page of the run and tada show count them.

Verified: make check on a027d7f, with one repeat of mcp-test after TestSizeOfArguments ran out of time on a loaded machine, and the real OpenHands server, also with runsc. No live provider was asked.

After the merge: an administrator approves backlog/read and backlog/plan_show again in each installation.
<!-- SECTION:FINAL_SUMMARY:END -->

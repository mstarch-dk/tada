---
id: TASK-33.4
title: 'Limits: an agent learns when an answer was cut'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-23T18:39:34Z'
updated_date: '2026-12-25T19:21:45Z'
field_updated_at:
  status: '2026-12-25T19:20:45.011Z'
  assignee: '2026-12-25T19:20:45.011Z'
  content: '2026-12-25T19:21:45.582Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Two answers can be cut without anybody noticing. OpenHands shows the model only 50,000 characters of a tool answer and removes the middle, while mcp-gateway passes on up to 256 KiB and records a success. And an answer of a model that ends at 32,000 tokens counts as a success, unless it is the last one; with Mistral, a tool call that was cut off is dropped without a word. The agent then works with half of the facts, and nobody can see it afterwards. Entries in the map: openhands-tool-answer, tool-result, model-answer.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A test shows both cases as they are today, with a fake tool and a fake model
- [ ] #2 An agent gets a complete tool answer, or a clear text that says that it is incomplete and how to ask for less
- [ ] #3 tool_calls and model_calls say when an answer was cut, and the page of the run shows it
- [ ] #4 A tool call that was cut off is reported to the agent for each provider, and never dropped without a word
- [ ] #5 Where an answer cannot be made smaller by asking for less, such as one item with many long criteria, the tool offers it in parts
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

---
id: TASK-33.4
title: 'Limits: an agent learns when an answer was cut'
status: To Do
assignee: []
created_date: '2026-12-23T18:39:34Z'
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

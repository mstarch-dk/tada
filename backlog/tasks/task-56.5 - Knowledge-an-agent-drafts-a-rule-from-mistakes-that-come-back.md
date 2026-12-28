---
id: TASK-56.5
title: 'Knowledge: an agent drafts a rule from mistakes that come back'
status: To Do
assignee: []
created_date: '2026-12-28T16:21:00Z'
labels:
  - backlog
  - definitions
dependencies:
  - TASK-56.1
  - TASK-56.3
  - TASK-56.4
references:
  - docs/research/agent-orchestration.md
  - docs/research/product-owner-review.md
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
parent_task_id: TASK-56
priority: low
type: feature
ordinal: 152000
workflow_history:
  - at: '2026-12-28T16:21:02Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Some corrections come back in one item after the other, such as a convention that nobody wrote down. A person then repeats them each time. The sources exist already: reasons of rejections, edits before the merge and findings of the reviewer.

A study on guidance files found no general gain and over 20% more cost, but agents did follow the instructions in them. So only short rules for what is unusual are worth it, and no descriptions of the repository. AGENTS.md is a protected path (ADR-0016): an agent can propose a rule and never write it there.

It needs some months of real runs. If few mistakes come back by then, decline this task.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 First it is counted on real runs how many corrections came back at least twice, and the owner decides whether the rest is built
- [ ] #2 An agent drafts a rule of at most two sentences, with links to the runs it comes from, and only if at least two runs show it
- [ ] #3 A rule reaches agents only after a person has put it into the product through a pull request of their own
- [ ] #4 A rule that a person declined is not proposed again
- [ ] #5 tada warns when the guidance file grows beyond a limit, which docs/limits names
- [ ] #6 A hostile text in a run cannot become a rule without a person who sees its source, and threat T25 covers it
<!-- AC:END -->

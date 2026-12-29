---
id: TASK-62.1
title: Formatted texts of agents and of the pull request
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T18:17:19Z'
updated_date: '2026-12-29T19:30:00Z'
field_updated_at:
  content: '2026-12-29T18:42:53.038Z'
  status: '2026-12-29T19:30:00.500Z'
labels: []
milestone: m-2
dependencies: []
parent_task_id: TASK-62
priority: medium
type: enhancement
ordinal: 163000
workflow_history:
  - at: '2026-12-29T18:17:20Z'
    status: In Progress
  - at: '2026-12-29T18:42:53Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-29T19:30:00Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The texts are Markdown, and the pages show them in a pre element. ADR-0035 wanted no library that makes HTML. A parser that only gives tokens needs neither HTML nor an exception from Trusted Types. The owner accepted the new texts of ADR-0035 and threat T12 on 2026-12-29.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Lists, tables, code, bold and line breaks of the reviewer, the effect, the closing note, the pull request and the plan of an agent look like that
- [x] #2 HTML stays text, no image loads, no address in such a text is a link, and hidden characters stay visible
- [x] #3 A text of which the parser would lose a word is shown as it is written, and each formatted text can be shown so
- [x] #4 ADR-0035, threat T12 and web/README.md describe it
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
marked, only its lexer: no dependencies. web/src/markdown.tsx builds React elements from the tokens, each text through Text. Extend the hostile text in App.test.tsx.
<!-- SECTION:PLAN:END -->

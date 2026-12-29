---
id: TASK-62
title: 'Page of a run: easier to read, and it leads to the decision (epic)'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-29T18:16:23Z'
labels: []
milestone: m-2
dependencies: []
references:
  - docs/adr/0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md
priority: medium
type: enhancement
ordinal: 162000
workflow_history:
  - at: '2026-12-29T18:16:24Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An approver has to scroll through about 20 sections of equal weight to reach the decision at the end of the page of a run, and texts of agents and the pull request are raw monospace text. The owner asked on 2026-12-29 for a UX analysis and accepted its plan: formatted text with a Markdown parser, and one page that is folded. The texts of ADR-0035 and threat T12 were accepted with it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The texts of agents and the pull request on the page of a run are formatted
- [ ] #2 What a run needs from a person, and the decision, are on the first screen
<!-- AC:END -->

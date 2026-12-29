---
id: TASK-62
title: 'Page of a run: easier to read, and it leads to the decision (epic)'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T18:16:23Z'
updated_date: '2026-12-29T19:30:04Z'
field_updated_at:
  status: '2026-12-29T19:30:04.356Z'
  content: '2026-12-29T19:30:04.356Z'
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
  - at: '2026-12-29T19:30:04Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An approver has to scroll through about 20 sections of equal weight to reach the decision at the end of the page of a run, and texts of agents and the pull request are raw monospace text. The owner asked on 2026-12-29 for a UX analysis and accepted its plan: formatted text with a Markdown parser, and one page that is folded. The texts of ADR-0035 and threat T12 were accepted with it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The texts of agents and the pull request on the page of a run are formatted
- [x] #2 What a run needs from a person, and the decision, are on the first screen
<!-- AC:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Merged as #214 and #216. #215 went into the branch of #214 and never reached main, so #216 has the same code. Not yet seen with a real run or on the pilot.
<!-- SECTION:FINAL_SUMMARY:END -->

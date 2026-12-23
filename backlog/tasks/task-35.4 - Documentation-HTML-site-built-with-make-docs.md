---
id: TASK-35.4
title: 'Documentation: HTML site built with make docs'
status: In Progress
assignee: []
created_date: '2026-12-23T20:49:08Z'
updated_date: '2026-12-23T21:19:38Z'
field_updated_at:
  status: '2026-12-23T21:19:38.077Z'
labels:
  - documentation
dependencies:
  - TASK-35.1
parent_task_id: TASK-35
priority: medium
type: docs
ordinal: 116000
workflow_history:
  - at: '2026-12-23T20:49:09Z'
    status: To Do
  - at: '2026-12-23T21:19:38Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The sources lie across the repository and link to code, so ready-made tools that expect one folder do not fit. A small Go tool can take the navigation from the contents files, so that there is no second configuration. No hosting: that is a separate decision of the owner.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 make docs writes dist/docs, with navigation and reading order from the contents files, and previous and next
- [ ] #2 Search, Mermaid diagrams and dark mode work from disk without a network, and no page asks another host
- [ ] #3 Links to files that are not in the site lead to GitHub at the commit of the build
- [ ] #4 A reader who knows only the site answers ten typical questions of users and administrators within three clicks each
<!-- AC:END -->

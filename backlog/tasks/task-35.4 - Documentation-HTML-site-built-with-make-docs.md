---
id: TASK-35.4
title: 'Documentation: HTML site built with make docs'
status: Done
assignee: []
created_date: '2026-12-23T20:49:08Z'
updated_date: '2026-12-23T21:29:17Z'
field_updated_at:
  status: '2026-12-23T21:29:17.028Z'
  content: '2026-12-23T21:29:17.028Z'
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
  - at: '2026-12-23T21:29:17Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The sources lie across the repository and link to code, so ready-made tools that expect one folder do not fit. A small Go tool can take the navigation from the contents files, so that there is no second configuration. No hosting: that is a separate decision of the owner.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 make docs writes dist/docs, with navigation and reading order from the contents files, and previous and next
- [x] #2 Search, Mermaid diagrams and dark mode work from disk without a network, and no page asks another host
- [x] #3 Links to files that are not in the site lead to GitHub at the commit of the build
- [x] #4 A reader who knows only the site answers ten typical questions of users and administrators within three clicks each
<!-- AC:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
make docs-site writes dist/docs, 149 pages. Looked at in Chromium from disk, in a container without a network: no request to another host, no script error, no page wider than a phone, dark mode, search. A reader who saw only the site answered ten questions within two clicks each; what it criticised is improved in the guides. The target is not called docs, because the rules of make check would read the path docs/ in other targets as a call of it. Not published anywhere.
<!-- SECTION:FINAL_SUMMARY:END -->

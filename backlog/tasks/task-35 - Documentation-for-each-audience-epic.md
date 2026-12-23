---
id: TASK-35
title: Documentation for each audience (epic)
status: Done
assignee: []
created_date: '2026-12-23T20:49:07Z'
updated_date: '2026-12-23T21:55:36Z'
field_updated_at:
  content: '2026-12-23T21:55:36.035Z'
  status: '2026-12-23T21:55:36.035Z'
labels:
  - documentation
  - epic
dependencies: []
priority: medium
type: docs
ordinal: 112000
workflow_history:
  - at: '2026-12-23T20:49:07Z'
    status: To Do
  - at: '2026-12-23T21:55:36Z'
    from: To Do
    status: Done
    checked: {ac: [1, 2, 3]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
About 165 Markdown files describe tada, but they were written while building it, for the person who builds it. Somebody who wants to use tada (product owner, operator, approver) or to run it (administrator) has no place to start: the use of tada is described inside docs/dev-setup.md, the runbooks have no index, and 10 of 18 alerts of the pilot have no instructions. The owner asked on 2026-12-23 for consolidated documentation with contents files for each audience and an HTML page, and approved the plan: existing files stay where they are, Markdown stays the only source, two new guides fill the gaps, and the site is built locally without hosting.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A user finds from docs/README.md how to describe work, release it, follow it and decide about it, without a developer document
- [x] #2 An administrator finds from docs/README.md how to set up, give access, connect a repository, do the routine work and react to each alert
- [x] #3 make docs-site writes a site to dist/docs that opens from disk
<!-- AC:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
docs/README.md leads users, administrators, developers and security reviewers to a contents page each. New are an introduction, a glossary, a guide for users, a guide for administrators with all alerts of the pilot, and the site of make docs-site. Tests find a broken link, a page that nobody can reach, a command without a row and an alert without a section. Merged with pull requests 114, 117, 118 and 119. Open, and said in the guides: no command registers a repository or sets its data level; the first commands for the alerts and the stop on the pilot were not tried there; a release, a plan and an approval were not tried while following the user guide. The rehearsal of the pilot (pilot-test) was stopped before its end for 118; its check of the alert rules had passed.
<!-- SECTION:FINAL_SUMMARY:END -->

---
id: TASK-35
title: Documentation for each audience (epic)
status: To Do
assignee: []
created_date: '2026-12-23T20:49:07Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
About 165 Markdown files describe tada, but they were written while building it, for the person who builds it. Somebody who wants to use tada (product owner, operator, approver) or to run it (administrator) has no place to start: the use of tada is described inside docs/dev-setup.md, the runbooks have no index, and 10 of 18 alerts of the pilot have no instructions. The owner asked on 2026-12-23 for consolidated documentation with contents files for each audience and an HTML page, and approved the plan: existing files stay where they are, Markdown stays the only source, two new guides fill the gaps, and the site is built locally without hosting.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A user finds from docs/README.md how to describe work, release it, follow it and decide about it, without a developer document
- [ ] #2 An administrator finds from docs/README.md how to set up, give access, connect a repository, do the routine work and react to each alert
- [ ] #3 make docs writes a site to dist/docs that opens from disk
<!-- AC:END -->

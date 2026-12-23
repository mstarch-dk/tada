---
id: TASK-32
title: Map of the limits in tada, linked along the paths they stand on
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-23T17:26:00Z'
updated_date: '2026-12-23T18:18:06Z'
field_updated_at:
  assignee: '2026-12-23T17:35:26.520Z'
  content: '2026-12-23T18:18:06.956Z'
labels:
  - documentation
dependencies: []
priority: medium
type: docs
ordinal: 102000
workflow_history:
  - at: '2026-12-23T17:26:00Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Limits stand behind each other on one path, and only the lowest one counts. Nobody could see which one: a limit of 64 KiB in mcp-gateway and one of 2 MiB in agentgateway were found by chance. A search found about 250, many of them defaults of third parties that nobody wrote down, and some are reached without a message or a log. The map lets a person find the limit that is effective, and get from a symptom to its cause. It changes no limit: each change is a decision of its own.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Every limit that the search found is in the list, or is left out with a reason, and each says whether it is verified or assumed
- [ ] #2 Each limit is linked to what it limits, the service or product that applies it, the place where it is set, and its steps on the paths
- [ ] #3 The eight paths (arguments and answer of a tool, answer of a model, run, sandbox, change to the product, plan with many items, upload) each show their effective limit and why
- [ ] #4 Limits that are reached without a message or a log, and candidates to revise, each have a section, and no limit was changed
- [ ] #5 A test fails when a listed limit, its error text or the version of a third-party product changes; a limit that is not listed gives only a remark
- [ ] #6 Starting only from an error text or a symptom, a person finds the limit
- [ ] #7 The owner chose, with the list in front of them, how to look at the links, and that view works
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Approved by the owner on 2026-12-23. 1) dev/limits checks docs/limits/limits.yaml and writes docs/limits/README.md. 2) Entries for runs, models, sandbox, access and third parties. 3) After TASK-29.12 and the new diagrams are merged: tools, backlog and database, make targets, rules, links. 4) Draft pull request. 5) Stop: the owner chooses the view (pictures, search command, clickable graph). 6) Build it, make check once, mark ready.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
List complete with 189 limits, 8 paths and 22 candidates, checked against the branch of TASK-29.12. Committed locally only: the tests need TASK-29.12 on main. Then: merge main, make targets, rules, links, draft pull request. The owner chooses the view.

TASK-29.12 is merged, and all entries fit to main. The owner chose pictures for each path and a search command (2026-12-23). A clickable graph was not wanted.
<!-- SECTION:NOTES:END -->

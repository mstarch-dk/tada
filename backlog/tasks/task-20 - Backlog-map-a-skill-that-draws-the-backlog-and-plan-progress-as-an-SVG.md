---
id: TASK-20
title: 'Backlog map: a skill that draws the backlog and plan progress as an SVG'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-21T21:07:34Z'
updated_date: '2026-12-21T21:15:59Z'
field_updated_at:
  status: '2026-12-21T21:07:39.511Z'
  assignee: '2026-12-21T21:07:39.511Z'
  content: '2026-12-21T21:15:59.761Z'
labels:
  - dev-tools
  - docs
dependencies: []
references:
  - plans/01-platform-plan-v3.md
modified_files:
  - .claude/skills/summarize-backlog/SKILL.md
  - Makefile
  - dev/README.md
  - dev/affected/rules.go
  - dev/backlogmap/
priority: medium
type: feature
ordinal: 68000
workflow_history:
  - at: '2026-12-21T21:07:34Z'
    status: To Do
  - at: '2026-12-21T21:07:39Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner wants to see the backlog and how far plan v3 has come at a glance and on demand: tasks with their state, their dependencies, the milestones and phases, an estimate of the work done that also counts the phases not yet in the backlog, and what the next phase consists of. Reading `backlog task list` and plan v3 section 16 by hand does not give that picture. A Claude Code skill runs a small Go tool, Graphviz lays out the graph, and the result is a file and a private claude.ai artifact.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `make backlog-map` writes `dist/backlog-map.svg` from the `backlog` CLI (JSON schema 2), without changing the backlog, in under 10 seconds
- [ ] #2 The map shows every task that is not archived with its state, in a column per phase or milestone, and its dependencies as edges, laid out by Graphviz in a Docker image pinned by digest and run without network; transitive edges are removed so it stays readable with 70 tasks and 130 edges
- [ ] #3 The top shows an approximate completion of plan v3 weighted by phase, with how it was computed and how uncertain it is printed next to it
- [ ] #4 A panel on the right shows the building blocks of the next phase of plan v3 that has no tasks yet
- [ ] #5 `.claude/skills/summarize-backlog/SKILL.md` runs the tool, checks `phases.yaml` against the plan, and publishes or updates one private claude.ai artifact
- [ ] #6 Unit tests cover the percentage, the DOT, the composed SVG and the match between `phases.yaml` and the plan; `dev/affected` has a rule for the new files and `make check` passes
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. phases.yaml from plan v3 section 16, progress.go with tests
2. Load task list and milestone list (JSON schema 2), DOT with transitive reduction, golden test
3. Graphviz in a pinned image without network; compose the SVG with top band and right panel
4. Makefile target, dev/affected rule, dev/README, SKILL.md
5. Run on the real backlog, publish the artifact, make check, pull request
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built after the upgrade to Backlog.md 2.0.5 (commit e867c70 on main). task list --json in schema 2 has the dependencies and isBlocked, so the tool needs one list call, plus --completed and the milestone list. Graphviz runs from a Dockerfile on the pinned Alpine, so the supply-chain check covers it. Artifact: https://claude.ai/artifact/J279fqMPkYu4heWiVZUqr4 (private).
<!-- SECTION:NOTES:END -->

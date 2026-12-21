---
name: summarize-backlog
description: Draw the backlog of tada as a landscape SVG map and publish it as a claude.ai artifact. It shows the tasks by phase with their state and dependencies, an estimate of how much of plan v3 is done, and the next phase. Use it when the user asks to summarize, visualize, map or show the backlog, asks how far the project is, or wants a fresh overview of the tasks.
---

# Summarize the backlog as a map

The map only reads the backlog. Never change a task to make the map look right.

## 1. Draw it

```bash
make backlog-map
```

This writes `dist/backlog-map.svg` and `dist/backlog-map.html`, which git ignores, and prints the number of tasks and the estimate. It needs Docker: Graphviz runs in a container without network, built from `dev/backlogmap/Dockerfile`. If the command fails:
- The backlog CLI printed another JSON schema. The tool reads Backlog.md 2 (schema 2). Say so, and don't work around it.
- Docker is missing. Say so. If Graphviz is installed locally, `go run ./dev/backlogmap -dot='dot -Tsvg'` works without Docker.

## 2. Check the phases against the plan

`dev/backlogmap/phases.yaml` holds the phases of `plans/01-platform-plan-v3.md` §16: name, planned weeks, the milestone or label of each, and the building blocks of the phases that are not in the backlog yet. `go test ./dev/backlogmap` fails when a name or a duration no longer matches the table.

Also read the notes under the table, `docs/research/success-criteria.md` and `backlog milestone list --show-completed`. Look for anything the test can't see:
- a new milestone that belongs to a phase,
- a phase that started (it then needs `milestone:` and `active: true`, and the previous phase loses `active`),
- changed deliverables or a changed gate.

If something is out of date, tell the user what and propose the change to `phases.yaml`. Don't change it silently.

## 3. Look at it

Convert the SVG to PNG and look at it, for example with `rsvg-convert` in a scratch container. Check that the labels are readable and nothing overlaps. Then report in a few lines:
- the estimate and the plain count of tasks,
- what is in progress,
- what is ready to start (`backlog task list --ready`),
- what is blocked, and by what.

The estimate is rough. Each phase counts with the weeks plan v3 planned for it, and inside a phase by the share of acceptance criteria checked. Phases that are not in the backlog yet count as 0 %. Say that it is about ±10 points, as the map does.

## 4. Publish it

Keep one private artifact, "tada backlog map", and republish it, so its link stays the same.

1. Before the first publish in a session, read the `guide` of the claude-artifacts server (topic `pages`).
2. Find the artifact with `list_artifacts` (query `tada backlog map`, only your own).
3. If it exists:
   - Call `get_artifact` for its version and read mode.
   - Republish with `publish_files`: `dist/backlog-map.html` as `index.html`, with `slug` and `base_version`, and `shared_live` if its read mode isn't `owner`.
4. If it doesn't exist, create it with `publish_files`: `dist/backlog-map.html` as `index.html`, title `tada backlog map`, icon `chart`.
5. Give the user the link. Never share the artifact: only the owner does that.

---
id: TASK-21.20
title: 'UI v1: runs, evidence and approval'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:40Z'
updated_date: '2026-12-23T20:38:57Z'
field_updated_at:
  status: '2026-12-23T20:38:57.252Z'
  assignee: '2026-12-22T11:55:52.395Z'
  content: '2026-12-23T20:38:57.252Z'
labels:
  - phase-2
  - ui
  - pilot
milestone: m-2
dependencies: []
references:
  - web/README.md
  - internal/promotion/README.md
  - docs/threat-model.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67200
workflow_history:
  - at: '2026-12-22T07:39:40Z'
    status: To Do
  - at: '2026-12-22T11:55:52Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T14:18:06Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-23T20:38:57Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner reviews and approves through the command line, and the evidence is text. Phase 2 adds more of it: findings, tiers, criteria. web/ is empty. The first version shows what exists today and approves through the same API, so it needs no other phase 2 task. Agent text in a page can attack its reader (T12).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 web is a React and TypeScript app with a Connect-ES client generated from proto, and login goes through Dex
- [x] #2 It lists work items and runs, and a run page shows steps, cost, gates with evidence and what was not checked, the diff and findings
- [x] #3 A person approves or rejects exactly one tree, through the same API as tada approve
- [x] #4 Text of agents is rendered as text, shown by a test with hostile content
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. A new read-only service OverviewService in internal/overview: list work items, list runs (also only those that wait for a decision), and the stored evidence of one gate in a generic form. No migration, nothing changed in internal/bugfix or internal/gates.
2. Login of a browser in internal/auth: authorization code with PKCE through Dex, a session cookie that scripts cannot read, refusal of requests from other origins. The development login gets a page for it. The command line stays as it is.
3. web/: React and TypeScript with Vite, a Connect-ES client generated from proto/ by make generate, few and pinned packages, npm run in a pinned Node image.
4. api serves the built app from the same origin with a strict content security policy, only where WEB_DIR and WEB_URL are set. The pilot does not set them (criterion 5 stays open).
5. Tests: hostile agent text is only text, the approval names exactly the tree on the screen, the login through the real Dex, the read API on a throwaway Postgres.
6. ADR-0035, architecture diagrams, supply chain (npm packages in the scan and the updates), docs, make check.
7. Look at it in a browser against the compose stack, with screenshots.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence 2026-12-22.
#1: web/ (React, TypeScript, Vite, Connect-ES from make generate). TestLogin and TestPages in make dev-e2e log a browser in through the real Dex and refuse a stranger; make auth-test.
#2: make overview-test (lists, evidence, the rights of api in object storage), make web-test, TestPages. Looked at in Chrome on Windows and in headless Chromium against compose, on 0b08a5e.
#3: web/src/App.test.tsx: the approval and the rejection name the tree on the page. Tried in a browser on a throwaway stack: the database had exactly the two trees, one approved and one rejected.
#4: 'text of an agent is only text' in App.test.tsx and source.test.ts; both fail when a block is rendered as HTML. In a browser with hostile text everywhere: nothing ran and no other host got a request.
#5 is open: the deployment on the pilot needs the owner's own yes. Before that, api needs https or a host name of its own, because cookies ignore ports (ADR-0035).
Checks: all required suites except pilot-test passed before the last merges of main (7c6c270; kind-e2e on 0b08a5e; scan on 14b75e2). On the owner's request they were not repeated after TASK-21.5 and TASK-21.7 were merged in. pilot-test has not passed: two old mistakes in its script are corrected here, and the steps after them have not been seen to pass.

2026-12-23: The criterion for the pilot moved to 21.31 [Phase 2 on the pilot]. All others are met, with the evidence in the notes.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Closed on 2026-12-23 by decision of the owner. The criterion for the pilot moved to 21.31 [Phase 2 on the pilot]. All others are met, with the evidence in the notes.
<!-- SECTION:FINAL_SUMMARY:END -->

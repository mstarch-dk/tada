---
id: TASK-21.20
title: 'UI v1: runs, evidence and approval'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:40Z'
updated_date: '2026-12-22T11:57:14Z'
field_updated_at:
  status: '2026-12-22T11:55:52.395Z'
  assignee: '2026-12-22T11:55:52.395Z'
  content: '2026-12-22T11:57:14.019Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner reviews and approves through the command line, and the evidence is text. Phase 2 adds more of it: findings, tiers, criteria. web/ is empty. The first version shows what exists today and approves through the same API, so it needs no other phase 2 task. Agent text in a page can attack its reader (T12).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 web is a React and TypeScript app with a Connect-ES client generated from proto, and login goes through Dex
- [ ] #2 It lists work items and runs, and a run page shows steps, cost, gates with evidence and what was not checked, the diff and findings
- [ ] #3 A person approves or rejects exactly one tree, through the same API as tada approve
- [ ] #4 Text of agents is rendered as text, shown by a test with hostile content
- [ ] #5 After the owner's yes, it runs on the pilot platform server behind the login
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

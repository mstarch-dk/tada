---
id: DRAFT-8
title: A service to rely on every day (epic)
status: Draft
assignee: []
created_date: '2026-12-28T19:35:13Z'
updated_date: '2026-12-28T19:35:13Z'
labels:
  - epic
  - beyond-pilot
dependencies: []
references:
  - docs/research/beyond-the-pilot.md
  - docs/adr/0012-mvp-infrastructure-cut-list-and-growth-path.md
  - >-
    docs/adr/0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md
  - docs/runbooks/update-pilot.md
priority: medium
type: feature
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pilot may stand still for a day. A tool for daily work may not. An update is tried on the real servers, and all runs wait during it. When a provider fails, a run fails too: model-gateway tries again and has no other provider. Nobody is warned before a provider retires a model.

Start rule: The pilot has ended, as docs/research/beyond-the-pilot.md defines it. The takeover between providers also waits for the trigger in ADR-0043: a provider fails often enough that runs need it. tada scoreboard shows the failures.

Features to refine into sub-tasks:
- Try an update, with its migrations, on a copy of the state before the real servers get it. First see how much of this make pilot-test does already.
- A warning when a provider announces the end of a model that a role uses.
- Another provider takes over when one fails. The data level and the rule about model families hold, and the record of the run names the change.
- Repeat the restore with the data of real work, and compare its time with the 3 minutes of the empty pilot.

The owner decides first: ADR-0012 asks for a separate staging cluster before the first production use. Recommended: a copy of the two servers that exists only during the test, which changes that ADR.

Not in this epic: Kubernetes, high availability, and more than one sandbox server. TASK-43 [Copy of the audit log] and TASK-47 [Security review from outside] stay tasks of their own.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 An update that would break is stopped on a copy, shown with one that is broken on purpose
- [ ] #2 The owner gets a warning about a model that will be retired before runs fail
- [ ] #3 The takeover between providers is built and tested with a provider that fails, or declined with the measured number of failures
<!-- AC:END -->

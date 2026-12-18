---
id: TASK-1.16
title: Study OpenHands (spike)
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - research
  - runtime
milestone: m-0
dependencies:
  - TASK-1.6
references:
  - plans/02-landscape-review.md
parent_task_id: TASK-1
priority: medium
type: spike
ordinal: 17000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
OpenHands is the largest open-source platform in tada's space (MIT core, K8s deployment, enterprise edition). Whether to adopt, wrap or only learn from it is the biggest build-versus-buy question; it should be answered from the code and a real run, not from marketing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Time-box of two days is respected
- [ ] #2 OpenHands is run locally against a fixture repo and attempts the seeded bug; the outcome, cost and transcript are recorded
- [ ] #3 docs/research/openhands.md covers: licence boundaries (MIT versus the enterprise directory), architecture (runtime, sandbox, event stream), Kubernetes deployment, how an external orchestrator could drive it, extension points, security posture and known CVEs, resource needs
- [ ] #4 A fit table rates yes, partial or no against tada requirements: egress control, run-scoped credentials, model base-URL override to a gateway, run manifest data, steering, recorded activity export
<!-- AC:END -->

---
id: TASK-1.16
title: Study OpenHands (spike)
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T16:22:00Z'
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
- [x] #1 Time-box of two days is respected
- [x] #2 OpenHands is run locally against a fixture repo and attempts the seeded bug; the outcome, cost and transcript are recorded
- [x] #3 docs/research/openhands.md covers: licence boundaries (MIT versus the enterprise directory), architecture (runtime, sandbox, event stream), Kubernetes deployment, how an external orchestrator could drive it, extension points, security posture and known CVEs, resource needs
- [x] #4 A fit table rates yes, partial or no against tada requirements: egress control, run-scoped credentials, model base-URL override to a gateway, run manifest data, steering, recorded activity export
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Read the code: OpenHands, software-agent-sdk, automation, OpenHands-Cloud (chart), sandbox-server, at pinned commits. Run untrusted code only in containers.
2. Read published security advisories from GitHub.
3. Build the go-stockroom fixture; run the OpenHands agent-server in a container with only the built repository and issue.md; drive it over its API as an external orchestrator would. Check the result with the hidden reproduction test.
4. Record outcome, cost, transcript and resource use in docs/research.
5. Write docs/research/openhands.md with the fit table, reusable for TASK-1.17.
Time-box: started 2026-12-18, ends 2026-12-19.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-18: docs/research/openhands.md drafted (licences, architecture, Kubernetes, API, security, resources, fit table). Harness tested with a fake model: agent-server 1.73.1 in a network without internet, driven over HTTP, model calls through a recording gateway stand-in; steering and pause work. Open: AC #2, the seeded bug with a real model. Needs an Anthropic API key from the owner.

2026-12-18: real run done with Claude Sonnet 5.5: fixed in 33 s, 6 model calls, $0.0553 (matches list prices). Hidden reproduction test fails on main and passes with the fix; all tests, build and lint pass; the agent's tests fail without the fix. Transcript and patch in docs/research/openhands-run/. Time-box: started and finished 2026-12-18. Not run: the pod-per-run setup on Kubernetes and Claude Code through ACP.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
docs/research/openhands.md answers what OpenHands is today and how it fits tada. The platform with multi-user and isolated sandboxes on Kubernetes is under a 30-day trial licence, so it is not a candidate. The MIT agent server can be wrapped as one executor: it ran behind a gateway with a run token and no internet, was driven over HTTP, and fixed the seeded bug for $0.06. Fit: yes for base-URL override, steering and activity export; partial for egress control, run-scoped credentials and manifest data.

For later tasks: the agent can read every credential its server holds (TASK-1.21); wrapping Claude Code through ACP is an option to weigh (TASK-1.18); a Docker network with --internal still reaches SSH on the host (TASK-1.29).
<!-- SECTION:FINAL_SUMMARY:END -->

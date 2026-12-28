---
id: TASK-55
title: 'Test on kind less often: Compose stays the main stack'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-28T08:18:41Z'
updated_date: '2026-12-28T08:29:41Z'
field_updated_at:
  content: '2026-12-28T08:29:41.478Z'
  status: '2026-12-28T08:29:41.478Z'
labels: []
dependencies: []
priority: medium
type: chore
ordinal: 146000
workflow_history:
  - at: '2026-12-28T08:18:42Z'
    status: In Progress
  - at: '2026-12-28T08:29:40Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-28T08:29:41Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pilot runs on Docker Compose. Kubernetes is the final deployment target, but it does not have to work all the time (decision of the owner, 2026-12-28). The charts, the cluster scripts and the Kubernetes sandboxes stay. kind-e2e is required today for changes that are not about Kubernetes, such as the start-up code of api, and repeats on kind what Compose already shows. Accepted: a fault that shows only in the cluster can reach main and is found at the end of an epic.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A change of the start-up code of a service recommends kind-e2e and does not require it
- [x] #2 A change of the charts, the cluster scripts, the Kubernetes sandboxes or a pinned security boundary still requires kind-e2e
- [x] #3 TestReleasedWork runs on Compose and is skipped on kind, and the rest of kind-e2e passes
- [x] #4 The end-to-end workflow on GitHub does not run kind, and says how to switch it on again
- [x] #5 The documentation says when kind-e2e runs and that a green main does not prove that the cluster works
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. dev/affected/rules.go: move what is not about Kubernetes from paths to broad. 2. Skip TestReleasedWork on kind. 3. Switch off the job e2e-kind in e2e.yml. 4. docs/checks.md, dev-parity.md, dev-setup.md and a note in ADR-0013. 5. make check, and one local kind-e2e.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
TASK-53 [Suites on GitHub], draft pull request mstarch-dk/tada#184, rewrites the same workflow. In the conflict, kind stays switched off.

Verified on 2026-12-28 on 4e2bf1d8: make check passed (dev-e2e with TestReleasedWork), and make kind-e2e passed with TestReleasedWork skipped. TestSelection shows criteria 1 and 2. The Go tests of kind-e2e took 227 s, against 317 s in the last complete run before. The whole suite took 8 min 49 s, about as long as before (8 min 41 s), but it ran beside dev-e2e and started the stopped cluster first. On GitHub (run 52255618114) the job for kind was skipped; the job for compose failed before any test, because the registry of the Forgejo image answered 503. It was not repeated. cmd/orchestrator-worker/provider.go still requires kind-e2e, because it sets up the Kubernetes sandboxes.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Compose stays the main local stack and kind stays for what is about Kubernetes. kind-e2e is required only for a change of the charts, dev/kind, the Kubernetes sandboxes or a security boundary, and is otherwise recommended. It no longer repeats TestReleasedWork, and it is switched off on GitHub.
<!-- SECTION:FINAL_SUMMARY:END -->

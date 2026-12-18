---
id: TASK-1.11
title: 'Spike: inner-loop tooling (Tilt vs Skaffold vs Make) and set up the winner'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T11:05:00Z'
labels:
  - env
  - tooling
milestone: m-0
dependencies:
  - TASK-1.2
  - TASK-1.7
  - TASK-1.10
parent_task_id: TASK-1
priority: medium
type: spike
ordinal: 12000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Edit-to-running time decides how pleasant the inner loop is for months. The plan leaves Tilt, Skaffold or plain Make open; a short measured comparison beats a guess.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Time-box of one day is respected; time spent is noted in the task
- [x] #2 The three options are compared on: edit-to-running time for a trivial Go service in kind, resource use, WSL2 behaviour and setup complexity, with measurements in the ADR
- [x] #3 Decision is recorded as an accepted ADR
- [x] #4 The chosen tool live-updates the sample service into kind in under 15 seconds after a code edit (measured)
- [x] #5 Compose-side hot reload (air or equivalent) is configured for the same sample service
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Sample service: dev/sample, a small stdlib HTTP server whose reply contains a constant to edit. It is a stand-in until cmd/api exists (TASK-1.13).
2. Measure in the kind cluster, with the experiments kept outside the repo: edit the constant, then poll a NodePort until the new text is served; several runs per variant. Make: host build, image, push, rollout; and a hand-written copy-into-pod variant. Skaffold: docker builder, ko builder, file sync with air in the pod. Tilt: host build with live_update. Also measure CPU and memory of the watcher, download size, and behaviour on a compile error, a crash and a deleted pod.
3. Choose, then set up the winner: pinned with checksum in tools.mk, config in the repo, a make target. Plain Make stays the entry point in any case.
4. Compose: the same sample service with air, source mounted read-only, in its own profile so make dev-up does not change.
5. ADR-0002 with the measurements, docs/dev-setup.md, port list, and a dated note in plan v3 that closes the open question.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Time spent: about 25 minutes on 2026-12-18 (11:34 to 11:59), of the one-day time-box.
Result: Tilt 0.38.0, pinned in tools.mk. Edit to running in kind, median of 7: make kind-dev 1.2 s (target 15 s), Skaffold 1.7 s with file sync and 5.4 to 5.5 s with image builds, Make 4.4 s with an image build and 0.9 s with a hand-written copy script. Compose with air: 0.7 s. All numbers are in ADR-0002.
Deciding difference: after a pod is deleted, Skaffold's file sync serves the old code of the image without a warning; Tilt serves the current code.
Also checked through the make targets: compile error, crash, deleted pod, Ctrl-C, kind-dev-down, a missing cluster, and both loops running at once.
The development image needs tini: entr as PID 1 does not exit on the stop signal, and deleting a pod took 30 s.
make doctor warns about ports 8085 and 10350 while Tilt runs, because it only recognises tada's containers.
Not tried: a checkout under /mnt/c, and opening the Tilt UI from a Windows browser.
ADR-0002 is Proposed and waits for Martin's acceptance (criterion 3).

Martin pointed out that Google archives the Skaffold repository on 2027-01-29. Confirmed on skaffold.dev and added to ADR-0002, with Tilt's own maintenance risk. The recommendation stays Tilt.

Martin accepted ADR-0002 on 2026-12-18.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Compared Tilt, Skaffold and Make in the kind cluster and set up Tilt (ADR-0002, accepted). make kind-dev updates a sample service in the running pod about 1.2 s after an edit (target 15 s); make kind-dev-down removes it. make dev-sample runs the same service in compose with air, about 0.7 s per edit. Tilt is pinned with checksums in tools.mk. Skaffold was slower, served old code after a pod restart, and its repository is archived on 2027-01-29. Checked by hand through the make targets: compile error, crash, deleted pod and Ctrl-C; lint and tests pass. Risk: Tilt depends mostly on one maintainer; the fallback is a small copying script. Not tried: a checkout under /mnt/c and the Tilt UI from a Windows browser.
<!-- SECTION:FINAL_SUMMARY:END -->

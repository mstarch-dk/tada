---
id: TASK-27
title: 'Cheaper pilot-test: rerun a step on kept servers'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T17:11:23Z'
updated_date: '2026-12-23T18:51:50Z'
field_updated_at:
  content: '2026-12-23T18:51:50.718Z'
  status: '2026-12-23T18:51:50.718Z'
labels: []
dependencies: []
references:
  - deploy/pilot/test/run.sh
priority: medium
type: chore
ordinal: 71000
workflow_history:
  - at: '2026-12-22T17:11:23Z'
    status: In Progress
  - at: '2026-12-22T18:40:32Z'
    checked: {ac: [1, 2, 3, 4, 5, 6]}
  - at: '2026-12-23T18:51:50Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
make pilot-test is one linear script that stops at the first failure and removes its servers. A mistake in a late step costs a full run of 20 to 30 minutes to find, another one to see whether the repair works, and hides the mistakes after it. By total time it is the third slowest check (5h46m in 28 runs since 2026-12-20), and half of its runs did not pass. Only the rehearsal in containers is in scope, not the real servers.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 After a failed step, a full run goes on with the steps that do not need it, lists every failed and skipped step at the end, and fails
- [x] #2 A full run checks everything that it checked before
- [x] #3 One command runs chosen steps again on the servers that the last run left, also after a step failed in its middle
- [x] #4 A partial run says that it is partial, and make check cannot count it as a passed pilot-test
- [x] #5 The time to find and confirm a repair in a late step is measured before and after
- [x] #6 deploy/pilot/README.md explains how to run a step again and which steps depend on which
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Step times and causes of failure from the records and the output of past runs. 2. Turn the steps of run.sh into functions with declared dependencies; keep the servers after a failure; STEP=<names> runs steps again. 3. One full run with mistakes seeded in two late steps, repair with STEP, then run every step that can be repeated once more. 4. Documents. 5. make check, which has the second full run. 6. Pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Where the time goes (full run of 2026-12-22 12:20, 1237 s): proof 356 s, ports and VPN 138 s, metrics and alerts 227 s, deployment 109 s, restore about 115 s, backup 103 s. With TASK-12.20 [Integrations on the pilot] a run takes about 1800 s; its step github took 301 s, half of it waiting for a second alert about a stopped service.

Why past runs failed: of the 14 that did not pass, 9 found the lock of another rehearsal after 12 to 52 s; since then a run waits for it. One stopped after 79 s in the deployment. The four expensive ones were late: the logs of a service once, when the workstation had slept, and the step of the protected paths three times, one mistake after the other (968, 1027 and 1585 s).

Chosen: steps as functions with declared dependencies, go on after a failure, keep the servers, STEP=. Not chosen: a faster port scan. A rate of 10000 instead of 2000 changes nothing, 130 s both times. The three scans in proof.sh are most of its 6 minutes; that file runs on the real servers too, so it did not change.

Measured, two mistakes seeded in one full run: the missing program name in protection.sh, as in the real mistake of #73, and a wrong expectation in secret. One run of 1576 s found both and also ran backup. To confirm a repair: deploy 82 s, protected 61 s, secret 24 s, restore 102 s. Before, the real case took 1585 s to find one mistake and 1792 s to confirm it. A full run at the end stays necessary. A full run is about 3 minutes shorter, because both stopped services share one wait: github 117 s instead of 301 s.

Repeating every step found what depends on more than the order: tokens without the right to delete, a repository of backup that protected reports, and an audit mark newer than the backup. It also found an old race: the timers of tada-protection and tada-github write the same temporary file as the check by hand; the rehearsal pauses them now.

The first make check found an old mistake after 101 s: pilot forgejo-tokens names tokens by the second, and gives tada-run-admin two. On a fast machine both get the same name. The name has nanoseconds now. STEP=tokens confirmed it on the servers that were left.

make check on 707711e passed: the full rehearsal took 1314 s, without a check less than before. The two full runs before this change took 1792 and 1826 s; the step github took 46 s instead of 301 s, and the machine was less busy.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
make pilot-test goes on after a failed step with the steps that do not need it, lists every failed and skipped step, and keeps the servers. STEP=<names> runs steps again on them; a partial run never counts as passed. Merged as pull request 91. Evidence: two mistakes seeded in one full run were both found in 1576 s, a repair in protected was confirmed in 61 s instead of 1792 s, and make check on 707711e passed with the full rehearsal in 1314 s. A full run at the end stays necessary.
<!-- SECTION:FINAL_SUMMARY:END -->

---
id: TASK-21.34
title: Runs follow the signed version of the definitions
status: Done
assignee:
  - '@claude'
created_date: '2026-12-28T15:46:09Z'
updated_date: '2027-01-01T20:44:33Z'
field_updated_at:
  status: '2027-01-01T20:44:33.203Z'
  assignee: '2026-12-28T21:06:10.513Z'
  content: '2027-01-01T20:44:33.203Z'
labels: []
dependencies:
  - TASK-21.33
references:
  - docs/adr/0036-the-owner-signs-each-version-of-the-definitions.md
  - docs/threat-model.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 148000
workflow_history:
  - at: '2026-12-28T15:46:10Z'
    status: To Do
  - at: '2026-12-28T21:06:10Z'
    from: To Do
    status: In Progress
  - at: '2026-12-29T08:39:21Z'
    checked: {ac: [2, 3, 4, 5]}
  - at: '2027-01-01T20:44:33Z'
    from: In Progress
    status: Done
    checked: {ac: [1]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found in the review of the general pipeline (TASK-21.24); the owner agreed to this task on 2026-12-28. A run takes its agents, prompts, pipelines, gates and guides from the binary of tada. The versions that the owner signs in platform-config are checked and stored, and the manifest of a run only names the one with the same text. So the signature protects the record, and does not decide what an agent is told (threat T17). It is no condition for the first real run of the general pipeline: the binary comes from a commit that the owner merged. ADR-0036 says that this is not built, so its text changes with this task, after the owner has accepted it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A run follows the newest signed version that was valid when it began, and keeps it to its end, also after a restart of the worker
- [x] #2 Without a valid version no run begins, and a person sees why
- [x] #3 A version that this tada cannot follow is refused before a run costs anything, and an update of tada and a new version can come in either order
- [x] #4 The manifest names the version that the run followed
- [x] #5 The owner has accepted the new text of ADR-0036, and the threat model and the runbook say what the signature now protects
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. **Read a version to follow it.** `platformconfig.Store.Follow(number)` returns a version, 0 for the newest, after it has checked the signature, the language (`definition.Load`) and what this tada can run (`bugfix.Supported`, today only looked at when a run begins). Four errors need a person: nobody may sign here, there is no version, it is not what the owner signed, this tada cannot follow it. No fallback to an older version or to the binary.
2. **Refuse early.** The synchronisation and `tada definitions sign` use the same check, so a version that this tada cannot run is not stored. It is tried again every minute: a version that needs a newer tada arrives by itself after the update. The other way round, a newer tada goes on with the stored version if it can, and otherwise no run begins until the owner signs one.
3. **One version for each run.** The activity `Definition` takes the newest version at the beginning, and its number goes into the plan of the run in Temporal. Every later step, also after a restart, a pause or an answer, reads that number. Models, type of work and tools were chosen when the run was made, perhaps from an older version, so `fit` compares them again before anything costs money. Runs from before this change follow the newest version. Gates of the prepared row follow the newest version, as they follow the newest tada today.
4. **No run begins without a valid version.** `StartQueued` leaves the queue alone and says why; api refuses a start with the reason, and the page of a release shows it. New metric and alert `DefinitionsUnusable`.
5. **api reads the versions too**, for models, roles and types of work. It needs the public keys (`DEFINITION_SIGNERS`) in compose, on the pilot and in the chart, and the right to read `definition_versions` (migration 00062, because 00060 and 00061 are in open pull requests).
6. **Manifest:** each definition with the number of the version that the run followed.
7. **Local stack:** the seed signs the next version when `definitions/` of the checkout changed, or local runs would keep the old text.
8. **Tests:** unit tests for `Follow`, `Supported` and the fixed version; `make definitions-test`; the flow tests get signed versions, with one that changes during a run and a killed worker.
9. **Texts:** the owner sees the new text of ADR-0036 first. Then T17 and O25 in the threat model, the runbooks, alerts.md, `limits.yaml`, the diagrams, and the READMEs.

The binary keeps `definitions/` for the seed, the tests, the evals and the old workflow `BugFix`. What tada knows (models, checks, tools, schemas) stays in the binary: a definition can only name it.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From the assessment of hardcoded values on 2026-12-28, for later and not in the scope of this task: quarantine, package-age, licences, environments and products are compiled in too. Quarantine is the likeliest to hurt, because one unstable test needs a deploy. They could join the signed versions after this task. Protected paths stay in the repository (ADR-0016).

2026-12-29: built in pull request 208, with the text of ADR-0036 and ADR-0032 that the owner accepted. Criterion 1 is open: TestWaits and TestOtherPipeline show that a run keeps its version when a newer one comes, but kill-test, which kills the worker, has no result yet. The owner tests in a later branch what had not passed: dev-e2e with its new limit of 15 minutes, bugfix-test, pilot-test and kill-test. The pilot is unchanged: after its update, the owner signs a version with the definitions of the new tada.

2027-01-01: kill-test passed on main at e7b0bce0, all 28 cases, run in three parts. TestWaits signs a newer version, kills the worker and shows that the run keeps its version under the next worker; it passed with bugfix-test on adb0d85c. In a few 'during' cases (Deliver, End) the step can end before the worker is killed; the test allows that, and the 'after' cases demand the kill. The other suites that were left have passed since: pilot-test and bugfix-test on adb0d85c, dev-e2e on ecb553f8 (branch of 21.37).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A run follows the newest signed version that was valid when it began, and keeps it to its end, also after a restart of the worker. Without a valid version, or with one that this tada cannot follow, no run begins. The manifest names the version. Pull request 208, ADR-0036.
<!-- SECTION:FINAL_SUMMARY:END -->

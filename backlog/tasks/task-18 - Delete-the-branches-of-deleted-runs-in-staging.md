---
id: TASK-18
title: Delete the branches of deleted runs in staging
status: Done
assignee:
  - '@claude'
created_date: '2026-12-21T19:28:00Z'
updated_date: '2026-12-23T18:51:50Z'
field_updated_at:
  content: '2026-12-22T09:03:49.288Z'
  status: '2026-12-23T18:51:50.014Z'
labels:
  - security
dependencies:
  - TASK-3
references:
  - docs/adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md
  - docs/adr/0016-protected-paths-and-dogfooding-rules.md
  - docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md
  - docs/threat-model.md
  - internal/recordeddata/keeper.go
  - internal/runcreds/
priority: medium
type: feature
ordinal: 66000
workflow_history:
  - at: '2026-12-22T09:03:49Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-23T18:51:50Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tada deletes a run and its evidence 180 days after the last use (ADR-0027), but the commits of its agent stay in the staging Forgejo on `run/<run id>`. So the code of an agent, with any secret that it wrote or copied, is kept without limit, longer than the evidence about it (threat T13). For a private repository that breaks the promise of the ADR.

The branch protection prevents the deletion. Tried on 2026-12-21 on a throwaway Forgejo 15: the API answers 403 "branch protected" for the bot of tada and for the administrator of runs, also when the branch has a rule of its own, and a deletion by git push is refused with "protected from deletion". The reason is the rule for `**`, which also keeps a run away from the branches of others (ADR-0016, ADR-0019). It must not become weaker, not even for a moment in which a run could use it.

Not urgent before the first runs expire, 180 days after the pilot starts. A repository with private or personal data needs it earlier.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 After a run is deleted, its branch `run/<run id>` disappears from staging without a person, also after a crash of the worker in between
- [x] #2 The branch of a run that still exists is never deleted
- [x] #3 A test on a real Forgejo of the pinned version shows both, and that a run can still not push to or delete any branch but its own, also while branches are being deleted
- [x] #4 It is documented whether the commits are gone from the repository in Forgejo after that, or when
- [x] #5 ADR-0027, the threat model (T13) and the runbook for recorded data no longer name the branches as a limit
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Design (ADR-0028, Proposed): Forgejo 15 refuses to delete a branch that any rule matches, and refuses to rename a protected one (tried 2026-12-21 on 15.0.14: without the rule ** the run administrator deletes it with 204; a rename is 403). So the rule ** is taken away for a short window, but only while nobody whom it restrains can write to the repository, under a lock that Issue also takes.

1. Database (migration 00013): a SECURITY DEFINER function deleted_runs(uuid[]) that names the ids with a run.deleted entry in the audit log and no row. A branch is deleted only for those, so an empty or wrong database deletes nothing. Queries: lock per staging repository (pg_advisory_xact_lock), and an entry branch.deleted in the audit log.
2. runcreds.Keeper.DeleteBranches: for each staging repository, list run/<uuid> and conflict/<uuid>/... branches; ask the database which runs are deleted; delete the open pull requests of those branches (refs/pull keeps commits); delete the rule of the run; then under the lock: check that no Forgejo user other than administrators and those on the list of ** can write to the repository (collaborators, teams, run users); take ** away, delete the branches, put ** back with protection.Apply. Put back also on an error.
3. Issue takes the same lock while it makes the user and its access, and first puts ** back if a crash left it missing. So no run gets access while the window is open.
4. recordeddata.Keeper calls DeleteBranches in each round, after the runs; a crash leaves branches that the next round finds.
5. Commits: Forgejo's cron git_gc_repos is off by default. Turn it on daily in dev compose, helm and the pilot; unreachable objects then go with the first gc 2 weeks after (gc.pruneExpire). Document this, the deleted-branch records (24 h) and pull requests.
6. Token of tada-run-admin needs write:issue for pull requests: seed, pilot script, helm comments; the owner rotates it on the pilot.
7. Test (make credentials-test, real Forgejo 15.0.14): branch of a deleted run goes, also after a crash in the window and with ** missing; a branch of an existing run and a run without a run.deleted entry stay; nothing happens while tada-agent or an active run can write; a run that is issued during deletion waits and can still not push to or delete other branches; commits unreachable (gc --prune=now in the container removes them).
8. Docs: ADR-0027, ADR-0016 (clean-up), threat model T13, runbook recorded-data, docs/architecture diagram.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-21: tried on 15.0.14: without ** the run admin deletes a branch (204); rename of a protected branch is 403; a pull request keeps refs/pull/<n>/head until it is deleted (needs write:issue); after the deletion the commit is still served by its hash; git_gc_repos is off by default and git gc keeps unreachable objects in a cruft pack for 2 weeks. Implemented as planned; TestDeleteBranches and TestDeleteBranchesAfterCrash pass on the pinned Forgejo. The migration is 00013 because TASK-12.13 has 00012 on its branch: merge that first, or renumber.

2026-12-22: main took ADR-0028 (snapshots) and migration 00013 (run messages), so the design is ADR-0029 and the migration 00014. The shared dev and kind databases had the function from the earlier 00013 of this branch; dropped it there so that 00014 applies. make credentials-test passed on 219ae97 and ec54611 (TestDeleteBranches, TestDeleteBranchesAfterCrash on Forgejo 15.0.14).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
orchestrator-worker deletes the branches run/<id> and conflict/<id>/... of deleted runs in staging, with their pull requests and rules, in each round of recordeddata (ADR-0029, Proposed). Forgejo deletes no branch that a rule matches, so the rule ** is taken away only while no user whom it restrains can write to the repository, under a Postgres lock that Issue also takes; Issue and the next round put ** back after a crash. Only runs with run.deleted in the audit log and no row qualify (deleted_runs, migration 00014). Forgejo's nightly git gc is on, so the commits go at most about 15 days later. Verified by make credentials-test on Forgejo 15.0.14: deletion, kept branches, refusal while someone can write, a run issued during the window waits and can push to nothing but its own branch, recovery after a crash, audit entries, and commits gone after gc. Follow-ups for the owner: accept ADR-0029; rotate the token of tada-run-admin on the pilot with write:issue; the pilot's nightly gc takes effect at the next deployment.
<!-- SECTION:FINAL_SUMMARY:END -->

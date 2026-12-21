---
id: TASK-18
title: Delete the branches of deleted runs in staging
status: To Do
assignee: []
created_date: '2026-12-21T19:28:00Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tada deletes a run and its evidence 180 days after the last use (ADR-0027), but the commits of its agent stay in the staging Forgejo on `run/<run id>`. So the code of an agent, with any secret that it wrote or copied, is kept without limit, longer than the evidence about it (threat T13). For a private repository that breaks the promise of the ADR.

The branch protection prevents the deletion. Tried on 2026-12-21 on a throwaway Forgejo 15: the API answers 403 "branch protected" for the bot of tada and for the administrator of runs, also when the branch has a rule of its own, and a deletion by git push is refused with "protected from deletion". The reason is the rule for `**`, which also keeps a run away from the branches of others (ADR-0016, ADR-0019). It must not become weaker, not even for a moment in which a run could use it.

Not urgent before the first runs expire, 180 days after the pilot starts. A repository with private or personal data needs it earlier.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 After a run is deleted, its branch `run/<run id>` disappears from staging without a person, also after a crash of the worker in between
- [ ] #2 The branch of a run that still exists is never deleted
- [ ] #3 A test on a real Forgejo of the pinned version shows both, and that a run can still not push to or delete any branch but its own, also while branches are being deleted
- [ ] #4 It is documented whether the commits are gone from the repository in Forgejo after that, or when
- [ ] #5 ADR-0027, the threat model (T13) and the runbook for recorded data no longer name the branches as a limit
<!-- AC:END -->

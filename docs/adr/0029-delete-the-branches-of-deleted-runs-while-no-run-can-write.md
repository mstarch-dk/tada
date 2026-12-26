# ADR-0029: Delete the branches of deleted runs while no run can write

- **Status:** Proposed
- **Date:** 2026-12-21
- **Deciders:** Martin Starch

## Context

[ADR-0027](0027-who-may-read-recorded-data-and-how-long-it-is-kept.md) deletes a run with its evidence 180 days after its last use. Its branch `run/<run id>` stayed in staging, with every commit of the agent, and so with any secret that it wrote or copied (threat [T13](../threat-model.md#t13-secrets-and-private-code-in-recorded-data)). So did the branches `conflict/<run id>/<commit>`, which the synchronisation of before 2026-12-25 makes when a change does not fit, and which have the commits of the agent as second parent. TASK-18 [Delete branches of deleted runs] asks to delete them without a person, without weakening what keeps a run on its own branch ([ADR-0016](0016-protected-paths-and-dogfooding-rules.md), [ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md)).

What Forgejo 15.0.14 does, tried on 2026-12-21 on a throwaway instance:

- **A branch that any rule matches cannot be deleted,** through the API or by `git push`, by `tada-bot` or by the administrator of runs, also when the branch has a rule of its own. The rule `**` matches every branch.
- **A protected branch cannot be renamed** either (403, "not allowed to push"). There is no way to move a branch out of the rule.
- **Without any rule that matches, the administrator of runs deletes it** (204).
- **The rule `**` restrains whoever can write to the repository and is not on its list:** the users of runs, while they are collaborators, and `tada-agent` in dev, through a team. Administrators of Forgejo or of the repository can change the rules anyway.
- **After the deletion, the commits are still there.** A reader can get one by its hash until `git gc` removes it. Forgejo's own task for that, `git_gc_repos`, is off by default. `git gc` keeps unreachable objects for two weeks (`gc.pruneExpire`), in a cruft pack that records their times.
- **A pull request keeps the commits under `refs/pull/<n>/head`,** also when the branch is gone. A run can open one in staging, although it cannot merge it. Deleting the pull request removes the reference, and needs the scope `write:issue`.
- Forgejo remembers a deleted branch for a day, so that an administrator can restore it while the commit exists (`deleted_branches_cleanup`).

## Decision

**`orchestrator-worker` deletes the branches of deleted runs in a short window without the rule `**`. The window opens only while nobody whom that rule restrains can write to the repository, and under a lock that the issue of new credentials takes too. So no run has access while it is open.**

### How it works

1. **Only runs that the audit log names as deleted.** A branch goes only if its run has a `run.deleted` entry and no row. The database answers this with `deleted_runs`, because services cannot read the audit log. So an empty or wrong database deletes nothing, and the branch of a run that exists is never deleted.
2. **In each round of [recordeddata](../../internal/recordeddata/keeper.go), after the runs.** For each staging repository, [runcreds](../../internal/runcreds/branches.go) lists the branches `run/<id>` and `conflict/<id>/<commit>` and asks the database about their runs. A crash leaves branches that the next round finds again.
3. **Before the window:** it deletes the pull requests of those branches, and then the rules of their runs. The rule `**` still protects the branches.
4. **The window,** inside a transaction with an advisory lock for the repository:
   1. If `**` is missing, it is put back first.
   2. It asks Forgejo for the permission of every user who is not an administrator and not on the list of `**`. If one can write, in any way, it stops, and the next round tries again.
   3. It deletes `**`, deletes the branches with an entry `branch.deleted` in the audit log each, and puts `**` back, also after an error.
5. **`Issue` takes the same lock** while it gives a new run access to the repository, and puts `**` back first if it is missing. A run that starts during the window waits for a few seconds. If the worker dies in the window, the lock ends with its connection, and the next run or round puts the rule back before anything else.
6. **The rule that is put back is the one of [internal/protection](../../internal/protection/forgejo.go),** which TASK-12.16 sets and compares.
7. **Forgejo runs `git gc` every night** on staging (`cron.git_gc_repos`, in dev, Helm and the pilot).

### When the commits are gone

| What | Until |
| --- | --- |
| The branches `run/<id>` and `conflict/<id>/…`, their rules and pull requests | Within an hour after the run is deleted, when nobody whom `**` restrains can write. Otherwise in the next quiet round |
| Forgejo's record of the deleted branch, for a restore | The next midnight after 24 hours |
| The commits and their files, for whoever can read the repository and knows a hash | The first nightly `git gc` that is two weeks after they became unreachable, so **at most about 15 days after the branch** |
| The squashed change on `main` of staging and of the product, if it was promoted | Kept: it is the product |
| Backups of the pilot | About 6 months, as for the rest of the data (ADR-0027) |

## Consequences

- ADR-0027, T13 and the [runbook](../runbooks/recorded-data.md) no longer name the branches as a limit. The note in ADR-0016 that cleaning up needs a moment without `**` "while no run is active" is now this process.
- **The token of `tada-run-admin` needs `write:issue`,** for pull requests. On the pilot, the owner makes a new one with [the runbook](../runbooks/change-pilot-secrets.md#tokens-of-forgejo); until then, a branch with a pull request stays, and the round reports the error.
- **A repository that always has an active run never gets its branches deleted.** The log says `somebody whom the rule for all branches restrains can write`, with the name. With one person and short runs this does not happen; with many, tada must stop new runs for a moment.
- **In dev, nothing is deleted,** because `tada-agent` can write to every repository through a team. The test takes it out of the team.
- A run that starts while branches are deleted waits for the lock. The window lasts as long as a few calls to Forgejo.
- `orchestrator-worker` can now take `**` away for a moment. It could always do that with the administrator's token; now it does it on purpose, and the audit log has the branches.
- **A daily `git gc` on staging** costs a little time at night. It also removes what a deleted repository or a reset left behind.
- The test is `make credentials-test` (`TestDeleteBranches`, `TestDeleteBranchesAfterCrash`), on the pinned Forgejo.
- Diagrams: [agent-run.md](../architecture/agent-run.md) and [services.md](../architecture/services.md).

*Note 2026-12-26, TASK-30.2:* the branch `candidate` has the commits of every change that stood in the [prepared row](../architecture/promotion.md#the-prepared-row). So when branches of deleted runs go, it goes with them, and `integrations` makes it again within a minute, without them.

## Alternatives considered

- **Take `**` away while no run is active in the database, without a lock** (the note in ADR-0016). A run that starts in the same second would get access while it is away; checking afterwards still leaves a moment.
- **Take the access of active runs away for the window.** No waiting, but a push of an agent fails in the middle of its work.
- **A rule with a pattern that excludes the branches to delete.** Forgejo's patterns cannot say "all but"; it would take an alternative for every character of the name. And at the moment of the deletion the branch is open to every writer in any case, because no rule may match it.
- **Rename the branch into a free name, then delete it.** Forgejo refuses to rename a protected branch.
- **Delete the reference in the repository on the disk of Forgejo.** Needs `orchestrator-worker` to reach the files of Forgejo, a much larger right, and the database of Forgejo would no longer match.
- **One repository per run in staging,** deleted with the run (ADR-0016's second choice). Clean, but changes the layers of ADR-0010.
- **Keep the branches, and only overwrite them.** Forgejo refuses force pushes too, and the old commits would stay.

## Revisit trigger

- tada moves to Forgejo 16 or later: check whether a rule can allow deletion, or exclude a branch.
- A repository where the log says for more than a week that the branches of deleted runs wait.
- More than one person, or runs that overlap all day.

# Changes side by side: going over, and a rewritten product

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): since 2026-12-25, each change is made on `main` of the product alone and has its own pull request ([how it works](../architecture/promotion.md#each-change-stands-alone)). This page is for the server administrator, for three occasions:

| What you see | Go to |
| --- | --- |
| You update a tada from before that day, or `tada status` says `HELD … changes of … still wait in staging/main` | [Go over from `staging/main`](#go-over-from-stagingmain) |
| The log of `integrations` says `the history of the product was rewritten` | [The product was rewritten](#the-product-was-rewritten) |
| `tada status` has a `row` that says `conflict`, `refused` or `broken`, or one that stays at `testing` | [A change does not move on in the row](#a-change-does-not-move-on-in-the-row) |

`HELD … 10 changes are open` is no fault. Somebody has to merge, close or reject some, and then the next run begins.

## Go over from `staging/main`

Before, changes stood on top of each other in the branch `staging/main` on Forgejo. The new version cannot promote them, because each one also contains the ones below it. So finish them first, with the old version. *These steps are tested only with stand-ins, and nobody has done them on the pilot yet.*

1. **Let nothing new begin.** For each repository where released items begin by themselves, use `orchestrator-worker auto-start <owner/name> off` ([the command](stop-runs.md#let-tada-start-released-items)). Start no run by hand.
2. **Let the runs end that work now.** `tada status` lists them. A run that works during the update cannot deliver its change, and a person gets it. One that waits for an answer can stay: it goes on from the new `main` after its answer.
3. **Decide about each change that waits:** approve it and merge its pull request, or reject it. The old version opens one pull request at a time, so wait for each merge.
4. **Pause:** `tada stop all "update"`.
5. **[Update](update-pilot.md).** The migration needs nothing from you.
6. **Look at `tada status` after two minutes.** No line begins with `HELD`. If one does, it names the items, and no run begins in that repository until you have finished them:

   | The item has | Do |
   | --- | --- |
   | An open pull request | Merge or close it on GitHub. That also counts during the pause |
   | No pull request, approved or not | `tada reject <run id> <tree> "made before the update"`, and start a new run later |

   Changes of a script or a recording stop nothing. They are withdrawn by themselves.
7. **Let it go on:** `tada resume all "updated"`, and switch `auto-start` on again.

The branch `staging/main` stays on Forgejo. Nothing reads or writes it any more. Make `main` the default branch in Forgejo under **Settings → Branches**, so that people see the right one.

**The way back** is the [backup](restore-pilot.md) from before the update, because the old version cannot follow several pull requests.

## A change does not move on in the row

tada tests the open changes together, in the order in which they will be merged ([how it works](../architecture/promotion.md#the-prepared-row)). `tada status` shows the row, with a reason for each change that is left out. The changes after it go on without it.

| State | Do |
| --- | --- |
| `conflict` | With `main`: tada tries once to repair it, after five minutes, and a comment on the pull request says what came of it. If that fails, or the conflict is with a change before it: solve it on the branch of the pull request on GitHub, or close it. tada sees the new commit and tests it. A change without a pull request yet: `tada reject`, and start a new run. If the reason says that the branch has no commit in common with main, somebody replaced the branch: close its pull request |
| `refused` | The change passed alone, and not together with the ones named. Look at the steps `row-gates` on the page of its run. Then the same as for a conflict |
| `broken` | `main` of the product does not pass its own checks. Repair it on GitHub; the row goes on by itself |
| Not in the row, and its pull request is open | A run works on [a comment, a failed check or a conflict](../guide/decide.md#ask-for-a-change), or its change waits for your approval. `tada status` lists it. Afterwards the pull request comes back into the row |
| `testing` for hours | A pause holds it back, or the sandbox server has no memory free: see the log of `orchestrator-worker` for `the prepared row` and `a sandbox waits for memory`. If the gates cannot work, tada tries again after an hour |

**To get a change through that tada leaves out,** press *Update branch* on GitHub. Its CI then tests both together, and the merge is yours to decide.

## The product was rewritten

tada copies `main` of the product to Forgejo with ordinary pushes only. If the copy has a commit that the product no longer has, somebody pushed to GitHub by force, or somebody other than tada wrote to `main` on Forgejo. **tada then opens no pull request in this repository,** and records only what people do with the open ones. New runs still begin at the old copy, so pause the repository first:

```bash
tada stop repository <owner/name> "the product was rewritten"
```

1. **Find out who did it and why.** Only `tada-bot` and administrators can push to `main` on Forgejo. If nobody did it on purpose, a login was stolen: replace the tokens, and see [threat model, T17](../threat-model.md#t17-tampering-with-definitions-gates-or-eval-cases).
2. **If the old history of the product is right,** restore it on GitHub. tada then goes on by itself.
3. **If the new one is right,** bring it to Forgejo:
   1. `tada status` shows no run that works in this repository. This matters: without the rule, a run could write to every branch.
   2. In Forgejo, note what the branch rule `**` says and delete it: **Settings → Branches**.
   3. With your own login for Forgejo, which must be that of an administrator. `FORGEJO` and `PRODUCT` are the addresses of the repository on both hosts:

      ```bash
      git clone --quiet --bare "$FORGEJO" copy.git && git -C copy.git fetch "$PRODUCT" main && git -C copy.git push --force origin FETCH_HEAD:refs/heads/main
      ```

   4. [Set the rule again](protected-paths.md#set-the-rules-again) at once.
4. `tada resume repository <owner/name> "…"`. A change that was made on a commit which is gone cannot be promoted: tada withdraws it, and a person starts a new run.

`make promotion-test RUN=TestCopyOfMain` does this on two throwaway Forgejos.

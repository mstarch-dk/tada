# Repair a damaged staging branch

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): what a person does when `staging/main` on Forgejo is damaged. It needs only git, so it also works when tada does not. [How staging is built](../architecture/promotion.md#how-staging-is-reset).

`make staging-test` runs the commands below on a throwaway Forgejo, exactly as they are written here.

## When

| Message of the synchronisation | Meaning | Go to |
| --- | --- | --- |
| `staging is damaged: commit … was not made by the synchronisation`, or another reason | The branch has a commit that tada did not make, or one with a wrong content | [A](#a-the-branch-has-wrong-commits) |
| `branch does not exist: staging/main` | Somebody lifted the branch rule and deleted the branch | [B](#b-the-branch-is-gone-or-was-rewritten) |
| `the history of the product was rewritten` | Staging is **not** damaged: somebody force-pushed `main` on GitHub | [D](#d-the-product-was-rewritten) |

tada changes and promotes nothing in this state. So there is time, and no need to stop it first. A pull request that tada has opened already stays open: do not merge it before staging is repaired.

## Prepare

You need a login for Forgejo that may push to `staging/main`: an administrator, or `tada-bot`. An agent's login is refused. `STAGING` is the address of the repository on Forgejo, and `PRODUCT` the one on GitHub.

<!-- commands: prepare -->
```bash
git clone --quiet --bare "$STAGING" repair.git
cd repair.git
```

## A. The branch has wrong commits

Look at the newest commits:

<!-- commands: look -->
```bash
git log -20 --first-parent --format='%H  %an  %cI  %s' staging/main
```

tada's own commits are called `Staging: reset to the product`, `Staging: change …` or `Staging: repair`. Go down from the top, past everything that is not. The first commit of tada **below the last wrong one** is the good one. If all have the right name, take the one below the commit in the message.

Look at what the wrong commits changed. If a person's work is in them, save it elsewhere first, since the next step takes it out of staging. It stays in the history.

Put the content of the good commit on top, with its hash in `GOOD`:

<!-- commands: repair -->
```bash
NEW=$(git commit-tree "$GOOD^{tree}" -p staging/main -p "$GOOD" -m 'Staging: repair')
git diff --stat "$GOOD" "$NEW" # shows nothing
git push origin "$NEW:refs/heads/staging/main"
```

It is an ordinary push, and no rule is lifted. If it is refused as `non-fast-forward`, somebody pushed in the meantime: start again at "Prepare", in an empty directory.

Continue with [Afterwards](#afterwards).

## B. The branch is gone or was rewritten

Find the hash of the last good commit, in this order:

1. `staging_commit` of the newest row in `promotions`, and the audit log in `events`
2. The second parent of the newest branch under `conflict/`, or the base of the newest branch under `run/`
3. A clone that somebody still has

A deleted branch is not yet deleted data: Forgejo still hands out the commit by its hash until it cleans up. With the hash in `GOOD`:

<!-- commands: find -->
```bash
git fetch origin "$GOOD"
```

If the branch was **rewritten**, continue with the last commands of A. If it is **gone**:

<!-- commands: restore -->
```bash
git push origin "$GOOD:refs/heads/staging/main"
```

If the commit is older than the last good state, changes that entered later are missing. Compare with the runs in tada's database that reached staging and are not promoted. They enter again from their `run/` branch.

## C. Nothing good is left

Start from the product, without any waiting change. If the branch does not exist, leave out `-p staging/main`.

<!-- commands: start-over -->
```bash
git fetch "$PRODUCT" main
NEW=$(git commit-tree 'FETCH_HEAD^{tree}' -p staging/main -p FETCH_HEAD -m 'Staging: reset to the product')
git push origin "$NEW:refs/heads/staging/main"
```

Nothing is lost on the product. Every change that waited for its promotion must enter staging again from its `run/` branch, and its gates run again.

## D. The product was rewritten

tada does not guess which history is right. Ask the person who did it. If the new history is right, use the commands of C. If not, restore GitHub's `main` first; staging then needs nothing.

## Afterwards

1. Let the synchronisation run. It brings in what happened on the product in the meantime, and refuses the branch if it is still damaged.
2. **After A and B, gate results and approvals stay valid,** because they belong to trees and the trees are the same. After C, everything is tested again.
3. **Find the cause.** Only `tada-bot` and administrators can push to this branch. A commit that neither tada nor a known person made means that a login was stolen: replace the tokens of both, and stop the runs on the repository.
4. Check that the rule `**` still exists: `make dev-seed-check` locally; the regular check of TASK-12.16 on the pilot.

# dev/sidebyside

The prototype of TASK-30.1 [Independent changes side by side] for tada (Think, Architect, Develop, Assure). It answers two questions of [ADR-0040](../../docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md): can changes that stand alone be open at the same time, and how does a person merge five of them in one sitting? **Nothing in use imports it.** The real one is in [internal/promotion](../../internal/promotion/row.go) since 2026-12-26, and this prototype goes when TASK-30.2 [Pull requests without an approval in tada] is done. The decision is in [ADR-0010](../../docs/adr/0010-forgejo-as-staging-layer-with-github-as-product.md#note-2026-12-22-independent-changes-and-a-prepared-row-for-the-merges).

```bash
go test ./dev/sidebyside                             # on plain git, about half a minute
make side-by-side-test                               # also on two real Forgejos, about 5 minutes
make side-by-side-test RUN=TestPlumbing       # what tada itself costs
```

## How it works

[row.go](row.go) is the whole idea. It puts the open changes in a row on top of `main` and calculates the tree after each merge. The gates test these trees in advance. A gate result belongs to a tree, so it still counts after the real merge if the tree is the same, whatever the way of merging and the hashes.

An update of a pull request is a merge of `main` into its branch, with an ordinary push. If somebody else pushed there, the push fails and the row is made again.

`Candidate` publishes the last state of the row as a branch, the presumed `main`. It is calculated anew when a change is rejected, amended or merged, and each version is a new commit on top of the old one. `TestRevertLosesAChange` shows why it is not repaired with reverts.

The five changes are real changes of `go-stockroom`, and the gates really build and test each tree.

## What tada itself costs

These costs are there for every project. Measured on 2026-12-22 with `TestPlumbing` here and `TestOverhead` in [internal/gates](../../internal/gates/overhead_test.go), on a machine with 16 processors that also did other work (load 7 to 10, and 22 for gVisor).

| Step | Median | Most | Depends on |
| --- | --- | --- | --- |
| Notice a merge | 30 s on average | 60 s | The round of `internal/promotion`, once a minute. Read from the code |
| Read `main` and the open branches | 0.3 to 0.5 s | 0.8 s | The number of open changes |
| Calculate the row | 0.1 to 0.2 s | 0.3 s | The same |
| Push the update | 0.5 to 0.6 s | 1.0 s | |
| **From noticing to the update** | **0.9 to 1.3 s** | **1.7 s** | 5 or 10 open; 10,000 more files add 0.1 to 0.2 s |
| Open a pull request, at night | 0.8 to 1.0 s | 1.2 s | |
| **One round of gates, without the commands of the project** | **7.8 s** with runc, **11.7 s** with gVisor | 9.1 s, 13.6 s | Four sandboxes, copies of the files, results. The scan for secrets is 0.2 s of it |

gVisor also makes the commands of the project slower: 13 to 21 s instead of 5 to 6 s for the fixture, partly because the machine was busier then.

## The wait, for any project

*Gates* is how long the commands of the project take in one round, with its tests three times. *CI* is its CI. *Look* is up to 60 s, and *12 s* is tada's part of a round with gVisor. The second of plumbing is left out.

| Way | Wait for each merge after the first | Gates again for five | CI again |
| --- | --- | --- | --- |
| All after each merge | look + 12 s + gates + CI | Up to 10 in the morning | Up to 10 |
| Only the next | look + 12 s + gates + CI | 4 in the morning | 4 |
| **Prepared row** | **look + CI** | **4 at night** | 4 |
| Row with CI ahead | look | 4 at night | 4 at night |
| One bundle | None | 1 at night | 1 at night |
| No rule | None, and `main` was in 4 states that nobody had tested | 0 | 0 |

`TestFormula` compares this with whole sittings, from 10 seconds of gates to 3 hours. If the person reads the next change meanwhile, that time comes off the wait.

"All" and "only the next" wait equally long, because the person merges in order: the extra work for the others is out of date after the next merge.

## When the order breaks

This depends on how gates and CI overlap, so it has no short formula. **As an example only:** a project with gates of 20 minutes and CI of 8, a person who reads each change for 5 minutes, and two rounds of gates at a time. None of these times comes from tada.

| Way | In order | Second one closed | A person commits to `main` |
| --- | --- | --- | --- |
| All after each merge | 1 h 36 min | 1 h 7 min | 1 h 41 min |
| Only the next | 1 h 36 min | 1 h 12 min | 1 h 41 min |
| **Prepared row** | **16 min** | **34 min** | **43 min** |
| Row with CI ahead | 0 | 34 min | 39 min |
| One bundle | 0 | 29 min | 29 min |

In a prepared row, 3 of the 4 rounds of the night are then repeated. `expected` in [sitting_test.go](sitting_test.go) has all numbers, and the tests compare them on plain git and on Forgejo. The merges, conflicts, refusals and approvals in them are real.

## Nothing is lost

| Case | What happens |
| --- | --- |
| Two changes edit the same line | Known when the row is made. The later one stays on its branch as it was, and the others go on with their results. The product refuses its merge. After a repair on its branch, it is merged with the work of both |
| Two changes break only together | The gates at night find it, although git sees no conflict. The later one is left out. **Without the rule, the same two break `main`** |
| A person commits to `main` just before a merge | The product refuses the merge, before tada has noticed anything. Both arrive |
| A change is rejected, amended, or comes back after a rejection | The candidate follows each time, with an ordinary push, and passes its tests |
| A person commits to the branch of a pull request while tada updates it | tada's push fails. The next row contains their commit, and its gates run again |

## Limits

- **GitHub itself was not used.** It answers more slowly than a local Forgejo, and a signed commit needs a few more calls. Its own merge queue was not tried: tada's gates would have to run for its temporary branches, and the stand-in has none.
- Commits of tada on GitHub have to be signed, also the one that updates a branch. `SetBranch` in `internal/promotion` forces, so it must not be used for that: it would remove a commit of a person.
- **The real gates compare with a record of `main`:** one more run of the tests for each new state. A foreseen state needs one too, unless the tests of the step before can serve as it. The numbers above leave this out.
- The row is in the order in which the changes were made. Nothing chooses a better one.
- Forgejo knows only some time after a push whether a branch is behind. The test waits for that.

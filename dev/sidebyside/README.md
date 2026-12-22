# dev/sidebyside

The prototype of TASK-30.1 [Independent changes side by side] for tada (Think, Architect, Develop, Assure). It answers two questions of [ADR-0040](../../docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md): can changes that stand alone be open at the same time, and how does a person merge five of them in one sitting? **Nothing in use imports it, and the promotion of today is unchanged.** The decision is in [ADR-0010](../../docs/adr/0010-forgejo-as-staging-layer-with-github-as-product.md#note-2026-12-22-independent-changes-and-a-prepared-row-for-the-merges).

```bash
go test ./dev/sidebyside                             # on plain git, about 20 seconds
make side-by-side-test                               # also on two real Forgejos, about 3 minutes
make side-by-side-test RUN=TestForgejo/staging       # one test
```

## How it works

[row.go](row.go) is the whole idea. It puts the open changes in a row on top of `main` and calculates the tree after each merge. The gates test these trees in advance. A gate result belongs to a tree, so it still counts after the real merge if the tree is the same, whatever the way of merging and the hashes.

An update of a pull request is a merge of `main` into its branch, with an ordinary push. If somebody else pushed there, the push fails and the row is made again.

The five changes are real changes of `go-stockroom`, and the gates really build and test each tree.

## Results

Each way merges the same five pull requests in the same order. "4 + 3" is at night + in the morning. The first round of gates and CI of each change alone is not counted.

| Way | Case | Wait | Gates again | CI again | Updates |
| --- | --- | --- | --- | --- | --- |
| **All after each merge** | In order | 1 h 36 min | 0 + 10 | 0 + 7 | 7 |
| | Everything read before | 1 h 56 min | 0 + 10 | 0 + 7 | 7 |
| | Second one closed | 1 h 7 min | 0 + 7 | 0 + 5 | 5 |
| | A person commits to `main` | 1 h 41 min | 0 + 12 | 0 + 7 | 7 |
| **Only the next** | In order | 1 h 36 min | 0 + 4 | 0 + 4 | 4 |
| | Everything read before | 1 h 56 min | 0 + 4 | 0 + 4 | 4 |
| | Second one closed | 1 h 12 min | 0 + 4 | 0 + 3 | 3 |
| | A person commits to `main` | 1 h 41 min | 0 + 5 | 0 + 4 | 4 |
| **Prepared row** | In order | **16 min** | 4 + 0 | 0 + 4 | 4 |
| | Everything read before | 36 min | 4 + 0 | 0 + 4 | 4 |
| | Second one closed | 34 min | 4 + 3 | 0 + 4 | 4 |
| | A person commits to `main` | 43 min | 4 + 3 | 0 + 5 | 5 |
| **Row with CI ahead** | In order | 0 | 4 + 0 | 4 + 0 | 4 |
| | Everything read before | 4 min | 4 + 0 | 4 + 0 | 4 |
| | Second one closed | 34 min | 4 + 3 | 4 + 3 | 4 |
| | A person commits to `main` | 39 min | 4 + 3 | 4 + 3 | 5 |
| **One bundle** | In order | 0 | 1 + 0 | 1 + 0 | 0 |
| | Everything read before | 0 | 1 + 0 | 1 + 0 | 0 |
| | Second one closed | 29 min | 1 + 1 | 1 + 1 | 0 |
| | A person commits to `main` | 29 min | 1 + 1 | 1 + 1 | 0 |
| **No rule** | All four | 0 | 0 | 0 | 0 |

Without the rule on up-to-date branches, `main` was in 3 or 4 states that nobody had tested. The bundle has one merge for all five, after everything was read. `expected` in [sitting_test.go](sitting_test.go) has these numbers, and the tests compare them on plain git and on Forgejo.

"All" and "only the next" wait equally long, because the person merges in order: the extra work for the others is out of date after the next merge.

**What the wait consists of,** in a prepared row: for each merge after the first, one minute until tada looks, and CI, less the time in which the person reads the next change. The gates come on top only without the row. With CI of 4 minutes nobody waits, with 15 it is 44 minutes.

## What is measured and what is assumed

| | Value | Where it comes from |
| --- | --- | --- |
| Number of gates, CI runs and updates | See above | **Counted** in the tests |
| Merges, conflicts, refusals, dismissed approvals | Real | Git, and Forgejo with the rules of the seed, a required check and the rule on up-to-date branches |
| One update of a pull request by tada | 1 to 3 s | **Measured** on Forgejo with many sittings at the same time. 0.1 s on plain git |
| Gates | 20 min | Estimate of ADR-0040; [ADR-0023](../../docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md) says 22. From the test times in the [readiness report](../../docs/readiness/market-radar.md) |
| CI on GitHub | 8 min | **Assumed:** one round of all commands in the readiness report. The repository has no time of the real CI |
| Reading one change | 5 min | What the owner said in the [baseline](../../docs/research/baseline.md) |
| Until tada notices a merge | 1 min | The longest wait of the round in `internal/promotion` |
| Gates at the same time | 2 | [ADR-0026](../../docs/adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md) |

## Nothing is lost

| Case | What happens |
| --- | --- |
| Two changes edit the same line | Known when the row is made. The later one stays on its branch as it was, and the others go on with their results. The product refuses its merge. After a repair on its branch, it is merged with the work of both |
| Two changes break only together | The gates at night find it, although git sees no conflict. The later one is left out. **Without the rule, the same two break `main`** |
| A person commits to `main` just before a merge | The product refuses the merge, before tada has noticed anything. Both arrive |
| A person commits to the branch of a pull request while tada updates it | tada's push fails. The next row contains their commit, and its gates run again |

## Limits

- **GitHub itself was not used.** Its own merge queue was not tried: tada's gates would have to run for its temporary branches, and the stand-in has none.
- Commits of tada on GitHub have to be signed, also the one that updates a branch. `SetBranch` in `internal/promotion` forces, so it must not be used for that: it would remove a commit of a person.
- **The real gates compare with a record of `main`,** which takes about 8 minutes for each new state on market-radar (ADR-0023). A foreseen state needs one too, unless the tests of the step before can serve as it. The numbers above leave this out.
- The row is in the order in which the changes were made. Nothing chooses a better one.
- Forgejo knows only some time after a push whether a branch is behind. The test waits for that.

# The general pipeline: scenarios and cost

Two records of 2026-12-25 about the pipeline `work` of tada (Think, Architect, Develop, Assure), for TASK-21.23 [General pipeline]. Nothing here used a real model.

## The scenarios of plan v3

[Section 17 of the plan](../../plans/01-platform-plan-v3.md#17-verification-of-the-platform) names what a test of the whole platform has to show. "Stack" means that the test runs on compose (`make dev-e2e`) and on kind (`make kind-e2e`). The other suites start containers of their own, once, because the cluster changes nothing about what they test.

| Scenario | Test | Runs on |
| --- | --- | --- |
| Definitions lead a work item to a branch with tests | `TestWork`, `TestReleasedWork` in [dev/e2e](../../dev/e2e/work_test.go): a bug by hand, and the other three types released and begun by tada | Stack |
| | `TestWork` in `make bugfix-test`: each type with exactly its gates. `TestWorkInOtherLanguages`: the same in C# and in TypeScript | Own containers |
| The gate stops a change that weakens a test | `make gates-test` | Own containers |
| Findings of the reviewer are stored | `TestReview` in `make bugfix-test`: a finding that blocks and is repaired, one that stands, and no usable review. `TestWork` and `TestReleasedWork`: the result | Own containers, stack |
| Gates judge with evidence | `TestFlow`, `TestWork` | Stack |
| An approval lets the change go on | `TestWhatApplied`, `TestPromotion` in `make promotion-test` | Own containers |
| A message to a working agent | `TestSteerAgent` | Compose. The cluster changes nothing about it |
| `await_input` waits and lets go of the sandbox | `TestWaits`, `TestWaitsDuringTheWork` in `make bugfix-test` | Own containers |
| `main` of the product moves | `TestProductMoves`, `TestSideBySide` in `make promotion-test`. Since 30.2 [Changes side by side] there is no common staging that could differ | Own containers |
| Promotion refuses another tree, and opens a pull request for the right one | `TestOtherBranch`, `TestPromotion` in `make promotion-test` | Own containers |
| *Left out:* the frozen test that shows the bug | 21.9 [Reproducer] is not built. The gate `reproduction` asks for the test | – |
| *Left out:* repairing a failed CI on the pull request | 21.19 [Follow-up on pull requests] is not built | – |
| *Left out:* a merge queue | Not built. Changes stand side by side, and a person merges each on GitHub | – |

**No test on the stack goes on to GitHub,** because tada never promotes the work of a script. `make promotion-test` has that part, with the database rows of a real run.

## What a run costs

**An estimate by arithmetic, and no measurement.** The implementer's figures are from the 15 recorded runs of the [baseline](baseline.md). There is no recording of the reviewer with a real model, so Sonnet's two baseline runs stand in for it.

| Part | Cost |
| --- | --- |
| Implementer, Mistral 5 Flash, one try | Median €0.05, highest €0.40 |
| Reviewer, Sonnet 5.5, one review | About €0.33 to €0.42. Its budget ends it at €0.80 |

| Run | Usual | At the limits of the reviewer and the highest try |
| --- | --- | --- |
| One try, one review | €0.40 to €0.50 | €1.20 |
| Two of each | €0.75 to €0.95 | €2.40, which the limit of a run ends at €2 |
| Three of each | €1.15 to €1.40 | €3.60, the same |

Against the [limits](../adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md):

- **€2 for a run holds.** It ends only a run in which everything is at its highest, and the work stays available.
- **€1 as unusual cost was too low.** A second review can reach it without any fault, and it pauses the whole repository. The owner set it to €1.50. Three reviews can still come close to it.
- **€10 in 24 hours** are about 20 runs with one review, and five at their limit. Before the reviewer, they were about 200 tries.
- **4 hours for a run** hold too: three tries and reviews at their limits would be 255 minutes, without the gates, so the limit ends such a run.

Real figures come with 21.28 [Comparison of the pipelines]. The page of a release shows an estimate of its own as soon as a repository, or tada as a whole, has three paid runs of a type.

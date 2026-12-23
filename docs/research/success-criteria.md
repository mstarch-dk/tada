# Success criteria for tada (Think, Architect, Develop, Assure)

**Status: accepted by Martin Starch on 2026-12-19.** They replace the criteria in [plan v3, section 16](../../plans/01-platform-plan-v3.md#16-roadmap), which has a note about it. Work of TASK-6, from the results in [baseline.md](baseline.md).

> **Note 2026-12-23, decision of the owner: wrong patches no longer decide about tada.** tada contributes tooling, controls, gates and security. It can hardly make a model write better code, so criteria 1 and 2 would judge the model and not tada.
>
> - **Criteria 1 and 2 are no longer targets,** and the second decision below, after phase 2, is dropped. Wrong results that somebody finds are still recorded.
> - **What counts instead:** which model did which work, how much of it was accepted, and what an accepted change cost. This steers the choice of models (TASK-21.25 [Scoreboard of models], TASK-21.30 [Model for each role]).
> - **Criteria 3 to 7 stay,** and are shown for each model where that is possible.
> - **Still open:** the first decision, after phase 1, has "at most 3 give wrong results" as a condition. The owner has not decided whether that stays.
>
> The text below is that of 2026-12-19.

## What the baseline says

An existing agent with Mistral 5 Flash, without tada, on twelve tasks of market-radar:

| | Result | Tasks | What it could be in truth* |
| --- | --- | --- | --- |
| Gives a usable patch | 12 | 12 | 74 to 100 % |
| **Patch gives wrong results in some case, and all tests pass** | **3** | **12** | **5 to 57 %** |
| Merged without changes to the code | 6 | 10 merged | 26 to 88 % |
| Reverted so far | 0 | 10 merged | 0 to 31 % |
| Model cost per merged pull request | €0.09 | 10 merged | One feature cost €0.40, the others €0.04 to €0.09 |
| Review by the owner | About 5 minutes | 10 merged | Estimate of the owner |

*\* 95 % confidence interval for tasks like these. It does not cover that the tasks were found by Claude, or that the same reviewer, Claude Code, judged all patches.*

**So the agent already finishes, and is cheap. What it lacks is a check that finds faults which tests miss.** In the baseline, Claude Code did that by hand, outside the process. tada is worth building if it does this reliably and by itself.

## Why the first criteria of the plan do not work

| Criterion in the plan | Problem |
| --- | --- |
| Rate of merged pull requests not lower | The baseline is at its maximum, so tada can only be equal or worse |
| At least 50 % of low-risk pull requests merged without code edits | The baseline has 6 of 10 already |
| Reviewer minutes lower | The 5 minutes rely on an analysis by Claude Code outside the process, whose time and cost nobody measured |
| Seeded defects caught above a threshold | Right idea, but without a number |

## The criteria

To be measured on market-radar by the end of phase 4, except where a phase is named.

| # | Criterion | Baseline | Target |
| --- | --- | --- | --- |
| **1** | **Review in tada finds faults that tests miss** (replay set below, end of phase 2) | Tests find none of the 5, which is how they were chosen | **At least 4 of 5** patches with wrong results stopped, and **at most 2 of 8** right patches stopped |
| **2** | **Patches with wrong results that reach the owner as "ready to merge"** | 3 of 12 | **At most 1 in 10,** over at least 30 tasks |
| 3 | Usable patches | 12 of 12 | At least 9 in 10 |
| 4 | Reverted within 30 days | 0 of 10 so far | Less than 5 %, over at least 30 merged |
| 5 | Merged without a person, or an agent outside tada, changing the code | 6 of 10 | At least 8 in 10 |
| 6 | Time of the owner per pull request, **without help from outside tada** | 5 minutes with such help | At most 10 minutes |
| 7 | Model cost per merged pull request, including all reviews and failed runs | €0.09, without the review | At most €1; for a small feature €3 |

- **1 and 2 decide.** 3 to 7 are limits that must not be broken on the way.
- **Time to merge is recorded, but has no target.** In the baseline it mostly shows waiting.
- **How 2 is measured:** after the owner's decision, someone outside tada examines a sample of patches as deeply as in the baseline. Otherwise tada would judge itself.

**The replay set** exists already: 17 patches from the baseline that passed all tests of their time. Five give wrong results (D2, D4, D7, D9, D10), four have only minor defects, and eight are right. Each is reviewed three times, and the majority counts. The four with minor defects are reported, without a target.

## Two decisions on the way

1. **After phase 1: continue?** Ten new tasks run through tada. Continue if at least 9 patches are usable, at most 3 give wrong results, and the cost stays within criterion 7. Phase 1 has no reviewer yet, so it cannot be better than the baseline, only as good.
2. **After phase 2: is tada better than something simpler?** The fair comparison is not the agent alone, but **the same agent followed by one review with a second model, without tada**. Run it on the replay set too. If it finds as many faults as tada, the gates are not worth their effort. Then reconsider what to build.

## What these numbers cannot show

- **30 tasks do not prove that 1 in 10 is better than 3 of 12.** That would take about 100 tasks on each side. 30 can show that something is clearly wrong. The replay set compares both on the same patches, so it needs fewer, but five is still very few. Add every new fault that tests miss.
- **The answers are not secret.** The defects are described in this public repository, and the corrections are in the history of market-radar. Reviews must run without internet and on the old version. Mistral may have been trained on them later. New faults should be kept out of public documents until they are no longer used for measuring.
- **Ten of the 13 merged tasks are bug fixes.** For features, refactorings and tests there is one task each.
- The targets are judgements, not results of a calculation.

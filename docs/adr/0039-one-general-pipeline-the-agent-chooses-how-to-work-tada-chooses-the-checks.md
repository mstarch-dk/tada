# ADR-0039: One general pipeline: the agent chooses how to work, tada chooses the checks

- **Status:** Accepted
- **Date:** 2026-12-22
- **Deciders:** Martin Starch

## Context

[ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md) allows bug fixes in phase 1, and small features, added tests and refactorings from phase 2. Only bug fixes have a pipeline. The direction so far is one pipeline for each type. The owner wants the agent to decide from the item what to do, as Claude Code does with the tasks of tada itself.

- **How tada itself is built.** No flow for bugs or features exists there. There is a task with criteria, rules for the repository in `CLAUDE.md`, `make check`, which selects the checks from the changed files, and a person who decides. The way is free, the proof is not.
- **The baseline.** One agent with one short instruction did bug fixes, small features, refactorings and added tests. [Of the twelve tasks that count, all patches were usable, and 3 gave wrong results](../research/success-criteria.md#what-the-baseline-says) while all tests passed. What was missing was a check, not a flow.
- **Real items are mixed.** A feature uncovers a bug, and a bug fix needs a small refactoring first.
- **Freedom has a danger.** An agent that also chooses its checks could call a bug a refactoring, and nobody would ask for the failing test.

## Decision

**All supported types of work go through one pipeline. The agent decides how it works and says so in a plan. tada decides what has to be shown, from the type that a person confirmed, the criteria and the change itself. The plan of the agent can add checks, and never remove one. Where the pipeline waits for a person depends only on the mode of the item ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)).**

```mermaid
flowchart LR
  item["Released item<br/>type, criteria"] --> agent["Agent<br/>works freely"]
  agent -- "change, plan" --> select["tada selects<br/>the checks"]
  item --> select
  agent -- "question, split,<br/>not needed" --> person["Stays in the backlog,<br/>next item"]
  select --> gates{"Gates"}
  gates -- "failed" --> agent
  gates -- "passed" --> review{"Reviewer"}
  review -- "blocks" --> agent
  review -- "no finding<br/>that blocks" --> approve["Pull request,<br/>person merges"]
```

### What the agent decides

1. **Its way:** what it reads, whether it writes the test first, in which order it works, and whether it repairs something small on the way that the item needs.
2. **Its plan,** a short file that it leaves with the change: the types of work that it did, how each criterion is shown, and what it did not do. In the mode `auto` it works in one session, so it can correct the plan while it learns. In `plan` and `manual` a person sees the plan first; the agent can still correct it, and the pull request shows the difference.
3. **How it ends:**

   | End | Then |
   | --- | --- |
   | A change | The checks begin |
   | A question, only if no reading of the item is sensible. Otherwise it notes its assumption | The item waits in `needs_info`, and tada takes the next one |
   | The item is too large, or really several | It proposes drafts ([ADR-0038](0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md)) |
   | Nothing has to be done, with the reason | The item is closed with this reason, and can be opened again |

4. **Which guide it uses.** What is specific to a type becomes a short text, such as "how to find the cause of a bug here". The agent gets a list of them and reads what fits. They are advice: no check depends on whether it followed one. *Note 2026-12-25: built, in [definitions/guides](../../definitions/guides).*

### What tada decides

| Check | Applies |
| --- | --- |
| `changed_files`, `secrets`, `build`, `lint`, `tests`, `existing_tests` | **Always** |
| Independent reviewer, with the item, the criteria and the plan | **Always,** after the gates |
| `reproduction`: a new test fails on the old code | Type **bug fix** |
| Each criterion has a test that passes. One without a test is noted on the pull request | Every item **with criteria**. A small feature must have some |
| At most 400 changed lines, counted as in ADR-0006 | Type **small feature** |
| Only test files changed. Whether the new tests catch a fault is shown as not checked, until 21.11 [Coverage and mutation] | Type **test addition** |
| No existing test changed. Whether the tests cover the code is shown as not checked, until 21.11 | Type **refactoring** |
| Dependencies and licences. A new package is noted on the pull request | **The change** touches a dependency |
| More reviewers by risk | **The change,** by the rules of 21.13 [Risk tiers] |

**A bug fix keeps the seven gates of [ADR-0023](0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md),** and gets the reviewer.

### How the selection stays honest

1. **A gate definition gets a second expression in CEL, `when`.** Without it, the gate always applies. It sees the confirmed type, whether there are criteria, the types in the plan, and facts about the changed paths. It sees no other text of an agent. It is compiled when it is loaded, like `pass` ([ADR-0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md)).
2. **tada asks each `when` twice: without the plan, and with it.** A gate applies if one answer is yes. So no plan and no careless rule can take a check away.
3. **Several types add up.** If a feature also repairs a bug and the plan says so, both sets apply.
4. **The type comes from a person,** at the release, and sets the minimum. If the agent finds another type, its plan adds the checks of that one too. Nobody is asked.
5. **The pull request says which checks did not apply, and why,** next to what was not checked. A plan that names another type than the item is shown first.
6. **An existing test may change if the item demands it.** For a feature this is normal. The plan names the test and the criterion, `existing_tests` then leaves out exactly this test, the reviewer judges whether the item really demands it, and the pull request shows it first. Any other failure in `existing_tests` is a failed try. A refactoring has no such exception. This is the only place where a plan loosens a check, and the reason why the reviewer is always required.

### What does not change

- **The refused types of ADR-0006,** also documentation alone and research. The gate on the changed files decides as before, whatever the plan says.
- **Limits, stops and three tries.** A finding of the reviewer that blocks counts as a failed try. Where a person decides is the subject of [ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md): at the release and at the merge, and in between only if the mode of the item says so. What this record calls "noted" is for the mode `auto`.
- **The definitions are protected paths.** Which checks apply is not in the product's repository.
- **More than one pipeline stays possible,** where the steps themselves differ. A dependency upgrade on a schedule may be the first.

### Introduction

1. **The ten pilot tasks run with the bug-fix flow,** as planned. This decision does not delay them.
2. **The new pipeline, `work`, runs beside it,** at first with the fake model.
3. **Both are compared on the tasks of the baseline.** This costs money and needs the owner's yes. On the ten bugs, `work` may give no fewer usable patches, no more wrong results, and may cost at most twice as much. *These are starting values, and ten tasks show only large differences.*
4. **Then `bugfix` goes,** and is kept as a guide. If `work` is worse only with a cheap model, that model keeps the old flow or gets stronger guides.

## Consequences

- **Features, refactorings and added tests come with one pipeline** instead of three.
- **Mixed work has a place,** and the type matters less for the work and more for the proof.
- **A run is harder to predict:** time and cost vary more, and two runs of one item can differ. The limits of [ADR-0026](0026-limits-of-runs-from-the-baseline-and-three-stops.md) hold, but come from bug fixes and may be too tight for features.
- **Much depends on the model.** The same freedom can suit one and confuse another. The comparison has to be repeated for each model that is used.
- **Much also depends on the criteria.** Bad ones give a well-tested wrong feature. 21.14 [Intake] should help to write them. Until then a person does.
- **The same agent writes the tests and the code,** also for a criterion. The reviewer is the check against a shared misunderstanding, which is why it is required.
- **The reviewer needs the implementer's model to be fixed.** It can no longer be chosen freely at each start (ADR-0037).
- **A test can be linked to a criterion that it does not show.** tada can check that it exists and passes, and the reviewer whether it fits.
- **Agents have to leave a plan and a change together.** Today it is one or the other. The artifact `plan` gets a second version, with types and criteria.
- When this is accepted: notes on ADR-0006, ADR-0023, ADR-0030 and ADR-0034, and in the plan, section 4. When it is built, [pipeline.md](../architecture/pipeline.md) changes.

### What it means for the tasks

| Task | Change |
| --- | --- |
| 21.26 [Connect the interpreter] | Also `when`, and which gates applied in the evidence |
| 21.23 [Bug-fix pipeline v2] | **Becomes the general pipeline,** with the types, the plan and the guides |
| 21.16 [Acceptance traceability] | Needed earlier. It no longer waits for all of 21.14, because a person can write the criteria |
| 21.10 [Independent reviewer] | Also gets the criteria and the plan |
| 21.9 [Reproducer] | **Optional.** The failing test stays required, a separate agent for it does not. Decide after the comparison |
| 21.8 [Test integrity] | More important, because features change tests |
| 21.25 [Phase 2 decision] | Measures the general pipeline |
| *New* | Gates for the size, for only tests changed and for no existing test changed, and the exception for a test that the plan names |
| *New* | The comparison of `work` and `bugfix` |

*Note 2026-12-23: the ten pilot tasks of the introduction are cancelled, so `work` waits for nothing there. The tasks were also gone through again: the plan that an agent leaves with its change is a task of its own, 21.29, and so are the models for each role, 21.30. 21.25 is now a scoreboard of models and no decision about the phase, and 21.28 also compares models on the same items. The pipeline does not wait for 21.11 [Coverage], 21.12 [Dependencies] and 21.13 [Risk tiers]. 21.12 has to exist before the mode `auto`, because there the checks decide about a new package ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)).*

*Note 2026-12-24: the exception of point 6 under "How the selection stays honest" is built, for the new gate `test_integrity` ([ADR-0045](0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md)). `existing_tests` follows with 21.27 [Checks by type]. There is also no exception when the plan itself says that the work is a refactoring.*

*Note 2026-12-24: TASK-21.29 [Plan with the change] built the plan and the four ends, and the implementer of `bugfix` already leaves one. The table above did not name every state: "closed" is `declined`, and an item with a proposal to split it goes to `needs_person`, because a person decides about the drafts. Nothing reads the plan to choose checks yet. If it is missing or wrong, the change goes on to all gates ([internal/bugfix](../../internal/bugfix/README.md#the-plan-of-the-agent)).*

*Note 2026-12-25: TASK-21.27 [Checks by type] built `when` and the three gates `changed_lines`, `only_tests` and `unchanged_tests`. Until the pipeline `work` exists (21.23), no pipeline has these three. "A bug fix keeps the seven gates" means all that it has today, which are nine. An item without a confirmed type gets every gate of its pipeline. `existing_tests` now leaves out the tests that the plan names, if they did change.*

*Note 2026-12-25, decided by the owner: a pure rename is no change of a test, for every type and also for a refactoring, and needs no entry in the plan. If the change renames something that the product declares, the tests of `main` may use the new name. `test_integrity` and `unchanged_tests` compare the tests with it, and `existing_tests` runs the tests of `main` with it. The conditions are in [ADR-0045](0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md). So a plan is still the only thing that an agent says and that loosens a check: a rename is found in the code, not claimed.*

*Note 2026-12-25, decided by the owner: the limit of 400 lines and "only test files changed" only warn. It is hard to foresee what a task needs, and gates that all have a veto would stop right changes. The reviewer and the approver see the warning ([ADR-0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md)). In the mode `auto`, the reviewer has to answer each warning; 21.23 [General pipeline] builds that.*

*Note 2026-12-25: TASK-21.16 [Acceptance traceability] built the gate `criteria`. It looks up the tests that the plan names for each acceptance criterion, and only warns. Whether a test fits its criterion is a question for the reviewer, and until 21.23 [General pipeline] no pipeline has one.*

*Note 2026-12-25, 21.23 [General pipeline]: the promotion asks for the gates that applied and for the reviewer. "Always" holds in the code too, so a definition cannot leave such a check out. The owner decided that `dependencies` is among them, because the code of a package runs in CI before anybody merges, and that `test_integrity` is not.*

*Note 2026-12-25, 21.23 [General pipeline]: `auto-start` chooses the pipeline for the released items of a repository, and with it which types can be released there. The default stays `bugfix` until 21.28 [Comparison of the pipelines].*

## Alternatives considered

- **A pipeline for each type.** Easy to predict and to compare. But each needs its own building, tests and upkeep, mixed work fits nowhere, and the steps would be nearly the same. What differs is the proof.
- **The agent decides everything, also the checks.** The least to build. It would judge itself, and a hostile text could talk it out of a check (T01).
- **A model that reads the item and chooses one of several pipelines.** Looks flexible, but every pipeline still has to exist, and a wrong choice at the start cannot be repaired.
- **A planning agent of its own before the work.** Its plan could be approved first, which the modes `plan` and `manual` give without another role. For every item it costs a second sandbox and session, and the one who plans does not learn from the code while working. Since a plan can only add checks, nothing depends on its being there first. It becomes useful for items that are larger than one change, and that is the planner of the backlog.
- **The type from the agent, without a person.** One decision less at the release. Then nothing sets the minimum.
- **Wait for the results of the bug-fix pipeline.** Safer. But phase 2 would perfect a flow for one type, and the real items of market-radar were mostly features and epics.

## Revisit trigger

- The comparison is done, or the model of the implementer changes.
- In more than one of ten changes, the approver or the reviewer finds that a check was missing for this kind of work.
- More than a third of the runs of one type fail or end with a question. It may need steps of its own.
- The reviewer or the reader often finds that a test was changed without need. The rule is then too loose.

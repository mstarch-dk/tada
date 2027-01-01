# ADR-0039: One general pipeline: the agent chooses how to work, tada chooses the checks

- **Status:** Accepted
- **Date:** 2026-12-22
- **Changed:** 2027-01-01, TASK-21.39
- **Not built:** the comparison with `bugfix` (21.28 [Comparison of the pipelines]). That the pull request says first if the plan names another type than the item
- **Deciders:** Martin Starch

## Context

tada does bug fixes, small features, added tests and refactorings ([ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md)). The first direction was one pipeline for each type. The owner wants the agent to decide from the item what to do, as Claude Code does with the tasks of tada itself.

- **How tada itself is built.** There is a task with criteria, rules in `CLAUDE.md`, checks selected from the changed files, and a person who decides. The way is free, the proof is not.
- **The baseline.** One agent with one short instruction did all four types. [Of the twelve tasks that count, all patches were usable, and 3 gave wrong results](../research/success-criteria.md#what-the-baseline-says) while all tests passed. What was missing was a check, not a flow.
- **Real items are mixed.** A feature uncovers a bug, and a bug fix needs a small refactoring first.
- **Freedom has a danger.** An agent that also chooses its checks could call a bug a refactoring, and nobody would ask for the failing test.

## Decision

**All supported types of work go through one pipeline, `work`. The agent decides how it works and says so in a plan. tada decides what has to be shown, from the type that a person confirmed, the criteria and the change itself. The plan can add checks. It can never remove one, with one exception for a test that the item asks to change.**

```mermaid
flowchart LR
  item["Released item<br/>type, criteria"] --> agent["Agent<br/>works freely"]
  agent -- "change, plan" --> select["tada selects<br/>the checks"]
  item --> select
  agent -- "question, split,<br/>not needed" --> person["Stays in the backlog,<br/>next item"]
  select --> gates{"Gates"}
  gates -- "failed" --> agent
  gates -- "passed, review due" --> review{"Reviewer"}
  review -- "blocks" --> agent
  review -- "no finding<br/>that blocks" --> approve["Pull request,<br/>person merges"]
  gates -- "passed" --> approve
```

### What the agent decides

1. **Its way:** what it reads, in which order it works, and whether it repairs something small that the item needs. A short guide for each type is advice, and no check asks for it.
2. **Its plan,** a file that it leaves with the change: the types of work that it did, the test for each criterion, and what it did not do. It can correct the plan while it learns. If the plan is missing or wrong, all checks for the confirmed type apply.
3. **How it ends:**

   | End | Then |
   | --- | --- |
   | A change | The checks begin |
   | A question, only if no reading of the item is sensible. Otherwise it notes its assumption | The item waits in `needs_info` |
   | The item is too large, or really several | It proposes drafts, and the item goes to a person |
   | Nothing has to be done, with the reason | The item is declined with this reason, and can be opened again |

### What tada decides

| Check | Applies |
| --- | --- |
| `changed_files`, `secrets`, `dependencies`, `build`, `lint`, `tests`, `existing_tests`, `test_integrity` | Always |
| Independent reviewer, with the item, the criteria and the plan | If the policy asks for it, after the gates |
| `reproduction` | Bug fix |
| `unchanged_tests` | Refactoring |
| `criteria`, `changed_lines` (small feature), `only_tests` (test addition) | They warn. The reviewer answers each warning, and without a review a person does |

[ADR-0034](0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md) says what each gate wants.

1. **The type comes from a person** and sets the minimum. An item without one gets every gate.
2. **tada asks each `when` twice: without the plan, and with it.** One yes is enough, so no plan can take a gate away. Several types add up.
3. **The code has a minimum that no definition can loosen:** the gates in the first row except `test_integrity`, a review that is due, and `reproduction` for a bug fix. If one of them was not part of the run, nobody can approve the change. What a person can accept when one of them fails is in [ADR-0046](0046-what-a-person-can-approve.md).
4. **An existing test may change if the item demands it.** The plan names the test and the criterion. The approver sees it first ([ADR-0045](0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md)), and the reviewer judges it if there is one. **Without a review that passed, such a change waits for a person in every mode.** A refactoring has no such exception. This is the only place where the word of an agent loosens a check.
5. **A finding of the reviewer that blocks counts as a failed try.**
6. **The pull request says which checks did not apply.**
7. **Each change has a risk tier:** documentation or tests only, low, medium or high. tada works it out from rules in the definition and from what it measured in the change, never from the word of an agent. What it cannot measure is high. A tier can ask for a review, if the policy says so, and for a second one after the first, by the same reviewer in a new sandbox. It never takes a check away, and never adds a stop for a person.

Where a run waits for a person is not a part of the pipeline. It depends on the mode of the item ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)).

### When a reviewer looks

**A review policy decides, and a person can overrule it for each item.** The values are `never`, `high_risk` and `always`. For one item, a person can also choose `by_hand`: no reviewer of tada works, and the change waits for a person in every mode. The choice on the item comes first, then the rules of the repository for a type of work or a label, of which the strictest counts, then its default. A person can change it before, during and after the work. An assistant can only make it stricter, and only where a setting lets it ask for reviews. An agent of tada has no say, and is not told. A stable product can have each change reviewed, and an experiment none.

**A review can also be asked for when the change waits for a decision.** That starts a review round: a run that begins with this change, and in which the reviewer looks after the gates. A finding that blocks goes back to the agent, as in every run. The result always waits for a person, in every mode.

**A setting says who may ask:** only a person, or also their assistant. The choice on the item comes first, then the rule of the repository for its type of work, as a person confirmed it, then the default of the repository, then that of the installation. Without any, only a person may, because an assistant would tend to ask each time, to be safe. Only a person changes the setting.

### Introduction

A real model works in `work` only in a repository where an administrator has allowed it, with a reason.

The older pipeline `bugfix` stays the default for released items until both were compared on the tasks of the baseline. On the ten bugs, `work` may give no fewer usable patches and no more wrong results, and may cost at most twice as much. Then `bugfix` goes. **Until then, a change of `bugfix` has no reviewer, and the minimum above does not count for it:** the promotion asks for a fixed list of gates. *These are starting values, and ten tasks show only large differences.*

More than one pipeline stays possible where the steps themselves differ, such as a dependency upgrade on a schedule.

## Consequences

- **Mixed work has a place,** and the type matters less for the work and more for the proof.
- **A run is harder to predict.** Time and cost vary more. The limits of [ADR-0026](0026-limits-of-runs-from-the-baseline-and-three-stops.md) come from bug fixes and may be too tight for features.
- **A high tier costs a second review,** within the same limits for the run. Both reviews come from one model, so they can miss the same fault.
- **Much depends on the model,** so the comparison has to be repeated for each model that is used.
- **Much depends on the criteria.** Bad ones give a well-tested wrong feature.
- **The same agent writes the tests and the code.** Without a review, the person who approves or merges is the only check against a shared misunderstanding.
- **A test can be named for a criterion that it does not show.** tada checks that it exists and passed, and the reviewer whether it fits.

## Alternatives considered

- **A pipeline for each type.** Easy to predict and to compare. But each needs its own building and tests, mixed work fits nowhere, and the steps would be nearly the same. What differs is the proof.
- **The agent decides everything, also the checks.** The least to build. It would judge itself, and a hostile text could talk it out of a check (T01).
- **A model that chooses one of several pipelines.** Every pipeline still has to exist, and a wrong choice at the start cannot be repaired.
- **A planning agent before the work.** It costs a second session for every item, and does not learn from the code while working. For items larger than one change, there is the planner ([ADR-0051](0051-a-planner-turns-a-specification-into-drafts.md)).
- **The type from the agent, without a person.** Then nothing sets the minimum.

## Revisit trigger

- The comparison is done, or the model of the implementer changes.
- In more than one of ten changes, somebody finds that a check was missing for this kind of work.
- More than a third of the runs of one type fail or end with a question. It may need steps of its own.
- The reviewer often finds that a test was changed without need.

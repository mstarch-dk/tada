# Beyond the pilot: plan v3 compared with the backlog

Assessment of 2026-12-28, at commit a4516706. It compares [plan v3](../../plans/01-platform-plan-v3.md) of tada (Think, Architect, Develop, Assure) with the backlog and with what is built, and asks what is missing after the pilot.

**The answer: five more epics, as drafts. None starts before tada has delivered real work.**

Decided by the owner on the same day:

- **After the pilot, tada is the owner's daily tool,** on several of their own repositories. It has no customers, and does not need Kubernetes yet.
- **New epics are drafts,** and each has a start rule.
- **No type of work that tada refuses is opened for now** ([ADR-0006](../adr/0006-supported-and-refused-task-types-for-the-mvp.md)).

## Where tada stands

| Phase of the plan | State | Missing |
| --- | --- | --- |
| 0 and 0.5: foundations, baseline | Done, except open criteria in 6 [Baseline] and 8 [Mistral] | – |
| 1: first value | Built, and runs on two servers | **12.21 [First real bug fix].** No change of a real product has gone through |
| 2: verification, definitions | Mostly built, and tried with scripted models | 21.24 [Security review], 21.28 [Comparison], 21.34 [Signed definitions]. 21.9 [Reproducer] and 21.11 [Coverage] were moved back |
| 3: promotion, integrations | Partly built early: GitHub App, follow-up on pull requests, stops, a pause after failures, and the [prepared row](../architecture/promotion.md#the-prepared-row), which does the work of a merge queue | Schedules, dependency upgrades, another provider when one fails |
| 4: workbench, outcomes | Partly: classes of failures, scoreboard, *Waiting for me*, reverts | Eval cases from real runs, seeded defects, time of the reviewer |
| 5: experiments | The eval harness; 56 [Knowledge] is planned | A comparison of two versions before one is used |
| 6: hardening | 47 [Security review from outside] is planned | The rest, on purpose |

**The largest gap is use, not features.** What real runs show may change every epic below.

## When the pilot ends

1. 12.21 [First real bug fix] is merged, and 21.24 [Security review] is done.
2. Ten released items went through one night, each with a pull request, a draft or a reason. This is criterion 1 of 30 [Unattended work].
3. The owner says so, after a look at what these runs showed.

## The drafts

In the suggested order. The size is as in [the research on agents](agent-orchestration.md#the-four-epics): M is two to four items, L is an epic of its own. The drafts have the features, the decisions of the owner and the criteria.

| Draft | Why | Size | Starts when |
| --- | --- | --- | --- |
| **DRAFT-5 [Connect a repository]** | Each new repository needs a new version of tada, and private ones do not work | M to L | The pilot has ended |
| **DRAFT-6 [Know when a goal is reached]** | An epic counts as done when its items are done. Nobody tests the parts together. It was B3 in DRAFT-2 [Lead for each epic] | L | One real epic with three items went through |
| **DRAFT-7 [Scheduled maintenance]** | A vulnerability that becomes known later is not found in `main`, and upgrades were never built | M | The pilot has ended. Can go beside DRAFT-5 |
| **DRAFT-8 [A service for every day]** | Updates are tried on the real servers. When a provider fails, runs fail | M | The pilot has ended. The takeover between providers waits for failures that really occur |
| **DRAFT-9 [Proof before a change counts]** | A new model or prompt takes effect without a test on known cases | M to L | 21.28 is done, and about 20 real runs exist |

**DRAFT-10 [Security check of the changed code]** is a single gate and no epic. It can come before the end of the pilot.

DRAFT-3 [Tiers of models] and DRAFT-4 [Review] stay as they are. The first step of DRAFT-4, measuring the reviewer, comes before DRAFT-9.

## Left out

| In plan v3 | Why not |
| --- | --- |
| Merge queue | The prepared row covers it, and only a person merges |
| Webhooks, import of GitHub Issues | Asking GitHub works without a public address. The owner ruled out Issues |
| Codex and Gemini CLI, an executor of our own | One executor is enough. 48 [OpenScale] adds a choice of models |
| Shadow runs, canary, bandits | Too few items to show a difference |
| Memory with pgvector, retrospective agent | 56 [Knowledge] covers the useful part |
| Playground, repeating a run from a step | Real failures have to show the need first |
| Kubernetes, high availability, several customers | Not needed for the daily tool of one person |
| Pipelines for release and incidents | [ADR-0018](../adr/0018-tada-ends-at-the-merged-product-pull-request.md) |
| Warm pool, more sandbox servers | Only when waiting time is measured and hurts |

**Look again** when somebody else wants to install tada or use it as a service. Then much of this table is needed.

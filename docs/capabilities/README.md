# Capability radar

**Where is tada (Think, Architect, Develop, Assure) strong, where is it weak, and what would raise a score?** Use it to choose what to build next. It describes 2026-12-22, commit 498aaf6.

[![Spider chart of tada's capabilities on twelve axes from 0 to 10](radar.svg)](radar.svg)

## What it says

- **tada is a safe, well-run platform around a narrow agent.** Operations, security and human control lead. What an agent can do, and which work reaches it, is far behind.
- **Verification is the gap that matters most.** Both criteria that [decide about tada](../research/success-criteria.md#the-criteria) are about finding wrong patches that pass all tests, and no part of tada looks for them yet.
- **More intake or more tools first would only make more unverified patches.** Their low scores are less urgent than they look.

**Suggested order:**

1. **Get the first real pull request out:** 12.16 [Protected paths], 12.20 [Integrations on the pilot], 12.17 [Security review], 12.21 [First real bug fix]. The ten pilot tasks of 12.18 are cancelled. This also lifts the ceiling of 6.
2. **Verification and measurement together:** 21.1 [Eval harness], then 21.10 [Independent reviewer]. One without the other cannot show that it works.
3. **Then roles and pipelines,** because the reproducer, intake and clarification all need 21.5 [Interpreter].

## The scale

| Score | Meaning |
| --- | --- |
| 0 | Nothing exists |
| 2 | A minimum exists, or only a design and decisions |
| 4 | Works for one fixed, narrow case |
| 6 | Covers what the pilot needs, built and tested |
| 8 | Proven in real use on more than one repository, and configurable without changing code |
| 10 | As good as the best products of this kind |

- **Nothing scores above 6 without real use.** tada has not delivered a real pull request yet.
- **Planned work does not count,** and neither does work on a branch that is not merged.
- **Odd scores lie between two levels.**
- **The scores are judgements,** made by Claude from the code, the documents and the backlog. A difference of one point means little.
- **Importance is separate from the score.** It says how much the axis matters now for the success criteria and the first real pull request.

## Scores

| Axis | Score | Importance now |
| --- | --- | --- |
| [Security and isolation](#security-and-isolation) | 5 | High |
| [Verification](#verification) | 4 | High |
| [Human control](#human-control) | 5 | Medium |
| [Agent tools and context (MCP)](#agent-tools-and-context-mcp) | 2 | Low |
| [Agent roles and pipelines](#agent-roles-and-pipelines) | 3 | Medium |
| [Models and executors](#models-and-executors) | 4 | Low |
| [Intake and triggers](#intake-and-triggers) | 1 | Medium |
| [Repository and task coverage](#repository-and-task-coverage) | 3 | Medium |
| [Delivery to the product](#delivery-to-the-product) | 4 | High |
| [Operator experience](#operator-experience) | 3 | Medium |
| [Operations and cost control](#operations-and-cost-control) | 6 | Low |
| [Measurement and learning](#measurement-and-learning) | 2 | High |

Left out on purpose: the quality of tada's own code, which is not a capability; several customers on one installation, which is phase 6; and proven value, which is the ceiling of 6 instead of an axis.

## Trust

### Security and isolation

*Can a hostile agent or repository do harm?* **Score 5.**

**Today:** agents run under gVisor on a server of their own, without provider or GitHub credentials, and egress is denied by default ([ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md)). Each run has its own credentials. The proof passes on the pilot servers, and no sandbox starts there without it. It is not a 6, because the [list of controls before the first real run](../threat-model.md#before-the-first-run-on-a-real-repository) has not been checked as a whole.

| Level | Means |
| --- | --- |
| 4 | Isolation works on a development machine |
| 6 | All controls of the threat model are checked on the pilot, and the owner allowed the first real run |
| 8 | Real runs on several repositories without an incident, and an outside penetration test |
| 10 | Tested again regularly from outside, and safe for customers who do not trust each other |

- **To 6:** 12.16 [Protected paths], 12.17 [Security review].
- **To 8:** 21.24 [Security review for phase 2 roles], then a penetration test (phase 6, no task yet).

### Verification

*Does tada find wrong patches that pass all tests?* **Score 4.**

**Today:** [nine gates](../../internal/gates/README.md) judge a bug fix in new sandboxes and are hard to cheat. Three more, for small features, added tests and refactorings, are ready for the general pipeline. A tenth one looks for the test of each acceptance criterion, and the approver has to confirm a criterion without one. They show that tests pass, not that the result is right. In the [baseline](../research/success-criteria.md#what-the-baseline-says), 3 of 12 patches gave wrong results although all tests passed. Those runs were made without tada, but its gates have no check aimed at such faults.

| Level | Means |
| --- | --- |
| 4 | Fixed gates on tests, lint, secrets and changed files |
| 6 | Criterion 1 is met: at least 4 of 5 wrong patches of the replay set stopped, and at most 2 of 8 right ones |
| 8 | Criterion 2 is met: at most 1 in 10 wrong patches reaches the owner over at least 30 real tasks, on more than one repository |
| 10 | Reviewers are measured all the time with seeded defects, and low-risk changes merge without a person |

- **To 6:** 21.10 [Independent reviewer] is the core, and needs 21.1 [Eval harness] and 21.6 [Typed artifacts]. 21.9 [Reproducer] helps. 21.8 [Test integrity] is built, and stops weakened tests, not wrong patches. *Note 2026-12-23: criteria 1 and 2 are [no longer targets](../research/success-criteria.md), so levels 6 and 8 need new words when the scores are next set.*
- **To 8:** more real tasks. Calibration with seeded defects is planned for phase 4, no task yet.

### Human control

*Can people approve, stop and redirect at the right moment?* **Score 5.**

**Today:** a person approves exactly one tree before anything reaches GitHub ([promotion](../../internal/promotion/README.md)). There are roles, limits and three stops ([ADR-0026](../adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md)). An operator can send a message to a working agent, interrupt it, pause a run and let it go on, or take it over, change the code themselves and hand it back to the same gates and reviewer. The approver sees a risk tier for each change and the rule that set it (21.13 [Risk tiers]).

| Level | Means |
| --- | --- |
| 4 | Approval, and a way to stop |
| 6 | Pause, resume and take over a run; the approver sees how risky a change is |
| 8 | Rules per repository decide who must approve; a limit on open reviews protects the reviewer |
| 10 | Low-risk changes skip the review after a good record, with random audits |

- **To 6:** 21.13 [Risk tiers] is built. The score is from before it.
- **To 8:** a limit on open reviews (phase 4, no task yet).

## Agent capability

### Agent tools and context (MCP)

*What can an agent use and know beyond the repository?* **Score 2.**

**Today:** an agent has a terminal, a file editor and a task list. Its MCP configuration is [empty on purpose](../../internal/executor/openhands/openhands.go). It can fetch packages only through the mirror. Which gateway to use is decided ([ADR-0015](../adr/0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md)), but nothing of it is built.

| Level | Means |
| --- | --- |
| 4 | One gateway with an allowlist per agent, a record of every call, and approval of changed tools; one or two tools work through it |
| 6 | It runs on the pilot with the few read-only tools that agents need, such as documentation of libraries, and agents hand over typed results |
| 8 | A new tool is added by configuration; memory per repository with review; evals show that the tools improve results |
| 10 | A broad catalogue, and tools chosen for each task by measured benefit |

- **To 4:** 21.17 [MCP gateway], without its last criterion, the pilot. 21.3 [Definition language], which it needs, is done.
- **To 6:** the pilot part of 21.17 and 21.6 [Typed artifacts]. **No task yet:** find out from failed runs which tools would have helped, and choose the servers.
- **To 8:** gated memory (phase 5, no task yet).

### Agent roles and pipelines

*Can flows and roles be defined without code?* **Score 3.**

**Today:** the only flow is [fixed code](../../internal/pipeline/README.md) with one agent role. The [definition language](../../internal/definition/README.md) and its validator exist, and describe that flow, but nothing runs a definition yet.

| Level | Means |
| --- | --- |
| 4 | The bug-fix flow runs from its definition, with the same results as now |
| 6 | Reproducer, implementer and reviewer work together in one pipeline, and definitions are versioned and protected |
| 8 | Several pipelines are in real use, and a change of a definition is tested on evals before it counts |
| 10 | tada proposes better definitions itself, and people approve them |

- **To 4:** 21.5 [Interpreter].
- **To 6:** 21.4 [platform-config], 21.6 [Typed artifacts], 21.10 [Independent reviewer], 21.23 [General pipeline]. 21.9 [Reproducer] is optional.
- **To 8:** a second pipeline, such as small features or dependency upgrades (no task yet).

### Models and executors

*Is there choice, and a fallback?* **Score 4.**

**Today:** Anthropic, Hetzner and Mistral work behind [one gateway](../../internal/modelgateway/README.md) that meters every call, limits its cost, and can record and replay. OpenScale is built in and closed until [ADR-0048](../adr/0048-approve-openscale-for-the-level-standard-after-its-answers.md) is accepted. There is one executor, OpenHands. If a provider is down, a call is tried again, but no other provider takes over.

| Level | Means |
| --- | --- |
| 4 | Several providers and one executor, chosen by hand |
| 6 | Another provider takes over when one fails, and each role has its own model policy |
| 8 | Two or more executors in real use, and models compared on tada's own evals |
| 10 | The best model for each task is chosen by measured quality and cost |

- **To 6:** each role has [a model of its own](../admin/models.md) now, also per repository. Fallback between providers is planned for phase 3, no task yet.
- **To 8:** adapters for Codex and Gemini CLI (phase 3, no task yet).

## Reach

### Intake and triggers

*How does work get in, and is it ready?* **Score 1.**

**Today:** an operator writes the bug in a file and starts the run with the command line. The person alone decides whether it is clear and suitable. That is safe, and enough for a few items.

| Level | Means |
| --- | --- |
| 2 | Unsuitable or incomplete items are refused by rules |
| 4 | An agent proposes type and acceptance criteria, asks questions, and a person confirms |
| 6 | GitHub issues arrive as work items, with a cost estimate and a search for duplicates |
| 8 | Schedules and events start work, each with its own budget |
| 10 | tada finds and ranks useful work itself |

- **To 4:** 21.14 [Check before the release], 21.15 [Clarification], 31.7 [Agent proposes criteria].
- **To 6:** 21.14 also brings the estimate and shows the duplicates. Import of GitHub issues is planned for phase 3, no task yet.

### Repository and task coverage

*Which repositories and kinds of work are supported?* **Score 3.**

**Today:** [environments](../../definitions/environments) exist for one real repository, market-radar (Python and Node), and three fixtures (Go and Node, one with Postgres). Only bug fixes have a flow. [ADR-0006](../adr/0006-supported-and-refused-task-types-for-the-mvp.md) allows four more types later and refuses the rest.

| Level | Means |
| --- | --- |
| 4 | Bug fixes are delivered in one real repository |
| 6 | Small features, tests and refactorings too, each with its own check |
| 8 | Three or more real repositories in different languages, and dependency upgrades |
| 10 | Most repositories can be added without help, also with user interfaces and changes across repositories |

- **To 4:** 12.21 [First real bug fix].
- **To 6:** 21.16 [Acceptance traceability] gives features their check. 21.23 [General pipeline] does the three types.
- **To 8:** a second real repository (no task yet). It would also show what in tada fits only market-radar.

### Delivery to the product

*Does an approved change reach `main` safely?* **Score 4.**

**Today:** [promotion](../../internal/promotion/README.md) compares the approved tree at the last moment, keeps staging and product in step, answers comments and failed checks, tries to repair conflicts with `main`, and records merges and reverts. It was tested against a stand-in and never against GitHub itself, and the service `integrations` runs on the pilot without a repository so far.

| Level | Means |
| --- | --- |
| 4 | Works against the stand-in for GitHub |
| 6 | Works on the pilot with GitHub, and tada reacts to failed checks and review comments |
| 8 | A merge queue handles several changes at once in several repositories |
| 10 | Conflicts and changes by people are resolved without help, and signals from production flow back |

- **To 6:** 12.20 [Integrations on the pilot], and 21.19 [PR follow-up] there too: it is built, and works against the stand-in.
- **To 8:** merge queue (phase 3, no task yet).

## Operation and learning

### Operator experience

*How easily does a person run, understand and review?* **Score 3.**

**Today:** the [command line](../../cmd/tada/main.go) covers the whole flow, from the work item to the approval and the outcome, with cost, transcript and gate results. The [pages in `web/`](../../web/README.md) show runs, evidence and differences, and a person approves there. The pilot has them since 2026-12-26; the score stays until they are used for a real change.

| Level | Means |
| --- | --- |
| 4 | A web page shows runs, evidence and differences, and a person approves there |
| 6 | Intake, questions and steering work there too, and failures are grouped by cause |
| 8 | An inbox ranks what needs attention; a run can be repeated from a step with a change |
| 10 | Somebody new reviews well on the first day, and most decisions take a minute |

- **To 4:** 21.20 [UI v1] is built. Its deployment on the pilot is missing.
- **To 6:** 21.18 [Live steering], 21.22 [Failure classification].
- **To 8:** the operator workbench (phase 4, no task yet).

### Operations and cost control

*Does it run reliably at a known cost?* **Score 6.**

**Today:** [two servers](../adr/0024-run-the-platform-server-with-docker-compose.md) are made from code. A restore on an empty server took 3 minutes. Alerts for a stopped service and a full disk arrived by mail, and [updates](../runbooks/update-pilot.md) follow a written procedure. Runs have limits on cost, time and number. All this was shown without real work.

| Level | Means |
| --- | --- |
| 4 | Runs on one machine by hand |
| 6 | Set-up, update, restore and alerts are tried on the pilot, and cost is limited |
| 8 | Months of real load; more sandboxes by configuration; budgets for each type of task |
| 10 | Survives the loss of a server without a break, and scales by itself |

- **To 8:** real use, which brings the first load. More than one sandbox server and budgets for each type: no task yet, and not needed now.

### Measurement and learning

*Does tada know if it is good, and does it improve?* **Score 2.**

**Today:** there is a [baseline](../research/baseline.md) with clear [success criteria](../research/success-criteria.md), but it was measured by hand and outside tada. tada itself records cost, merges, edits by people before a merge, and reverts, and `tada scoreboard` shows them for each model. It has been tested with made-up runs only. The eval harness is written on a branch and is not merged, so it does not count yet.

| Level | Means |
| --- | --- |
| 4 | The replay set runs with one command and reports against criterion 1 |
| 6 | Real runs are measured against all criteria, failures are classified, and new faults become eval cases |
| 8 | Two versions of an agent are compared on the same tasks before one is used, on several repositories |
| 10 | tada learns from failures and proposes improvements that are proven before they are used |

- **To 4:** 21.1 [Eval harness].
- **To 6:** real runs, 21.22 [Failure classification]. Time of the reviewer: no task yet.
- **To 8:** paired evaluation (phase 5, no task yet).

## Keep it current

- **Score again after a milestone or a decision about direction,** not after each task. Read the level first, then look for evidence in the code. Do not score from the state of a task alone.
- **Change a level only with a reason in the history below,** or scores can no longer be compared.
- **Change `radar.svg` together with the table.** A point lies at 30 units for each score from the centre (600, 520). The first axis, security, is at -120 degrees, and each next one is 30 degrees further clockwise. The score is also in the text `desc` and in the `title` of its point.

| Date | Commit | Change |
| --- | --- | --- |
| 2026-12-22 | 498aaf6 | First assessment |

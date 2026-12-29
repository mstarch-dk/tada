# ADR-0026: Limits of runs from the baseline, and three stops that need only the database

- **Status:** Accepted
- **Date:** 2026-12-21
- **Changed:** 2026-12-28, TASK-30.3, TASK-31.7, TASK-58
- **Deciders:** Martin Starch

## Context

An agent can loop, wait for ever or spend money without a result ([T29](../threat-model.md#t29-exhausted-budget-compute-or-reviewers)). So a run needs limits that fit the work, all runs together need one, and a person has to be able to stop everything within 30 seconds, also when `api` is down.

What the [baseline](../research/baseline.md) measured, for one task with one try:

| Model | Runs | Cost: median, highest | Minutes: median, highest | Calls: median, highest | Longest time without an event |
| --- | --- | --- | --- | --- | --- |
| Mistral 5 Flash | 15 | €0.05, €0.40 | 11, 23 | 29, 102 | 7 min 45 s |
| GLM 5.3 | 6 | €0.95, €1.38 | 18, 36 | 72, 79 | 4 min 14 s |
| Sonnet 5.5 | 2 | $0.40, $0.45 | 5, 7 | 24, 28 | 35 s |

The limits are for Mistral, with which the pilot begins.

## Decision

**A run waits until the worker lets it begin. Every decision about beginning, stopping and pausing is made in Postgres, one after the other. Definitions can lower the limits, and never raise them.**

| Limit | Value | Reason |
| --- | --- | --- |
| Cost of a run, all tries together | €2 | Three tries at the highest cost of Mistral are €1.20. `model-gateway` also holds back the highest possible cost of a call before it sends it |
| Unusual cost, after which the run begins no other try | €1.50 | A run with two reviews can cost €1 without any fault ([estimate](../research/general-pipeline.md#what-a-run-costs)) |
| Cost of all runs and of planning in 24 hours | €10 | Five runs at their limit. What active runs may still spend counts as spent. Planning has a limit of its own within it ([ADR-0052](0052-planning-asks-models-without-a-run-and-has-an-account-of-its-own.md)) |
| Runs at the same time | 2 | A sandbox of market-radar may use 7.1 GB, and the server has 16 |
| Open changes of a repository at the same time | 10 | More would only bury the reader ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)) |
| Calls of the model in a try | 150 | 1.5 times the highest |
| Time of a try | 45 min | Twice the longest of Mistral |
| Time without an event of the agent | 20 min | 2.5 times the longest silence, which was a test run |
| Time of a run | 4 h | Three tries, each with a round of gates at about 25 minutes |
| Time without any sign of life | 90 min | Longer than the gates need |
| Failed runs in a row, which pause the repository. An item that was only too hard does not count | 3 | If one of five fails, three in a row happen by chance in less than 1 of 100 |

### How limits work

1. **They are one row in the database.** An administrator changes the cost of a day, the cost of planning, the runs at once and the open changes on the page, up to a ceiling. Only the server can raise a ceiling or change the other limits. A run keeps those that it was started with.
2. **The lowest counts:** that of the row, of the pipeline and of the agent. So a mistake in a definition cannot spend more than whoever runs tada allows.
3. **At a limit the work stays available.** The patch is stored before the sandbox goes, and a person gets the item with the reason.
4. **A model call has 10 minutes for all attempts together, and the agent waits 12.** If the agent gave up first, it would send the same request again and pay twice.
5. **A sandbox starts only when all of them together fit into the memory of the server.** Otherwise it waits, for at most an hour.

### How stops work

1. **There are three:** a run, a repository, and everything. The last two are also a pause, because otherwise the next run would take the place. A pause also holds back new pull requests.
2. **A stop needs only the database.** From then on `model-gateway` refuses the run. The command on the server also removes the sandbox and blocks the Forgejo user itself. So neither `api` nor Temporal nor the worker has to run.
3. **An operator may stop, and only an admin ends a pause.**
4. **A run that a person stopped is no failure,** and does not end a row of failures.
5. **tada tells about a pause where people already look,** such as `tada status`. When tada itself pauses a repository, the pilot also sends a mail ([alerts](../admin/alerts.md#repositorypaused)). A pause by a person sends none.

[Stop runs](../runbooks/stop-runs.md) has the steps.

## Consequences

- **Raising a limit in the database above the definitions has no effect.** Raise the budget in the definition too.
- **GLM 5.3 reaches the limits early,** because its costliest run fits below €2 only with one try. Raise them before using it.
- **Nobody is woken up.** A pause at night is usually seen in the morning.
- **An active run blocks up to €2 of the day** although it usually costs a few cents.
- **A stop loses what the agent changed since the last commit.** Waiting for the patch would keep the sandbox alive.
- **A patch above 20 MB is kept without its largest files,** and the reason names them.

## Alternatives considered

- **The limits in the workflow of Temporal.** Two workflows cannot see each other, and a stop would depend on Temporal.
- **Limits in environment variables:** a change would need a restart, and services could disagree.
- **Only the spending limit at the provider.** It stays as the last resort, but it stops every repository and comes late.
- **A budget in a definition that can also raise a limit.** See point 2.
- **Refuse a definition whose budget is above the limit.** Then a lower limit, set in a hurry, would stop all runs instead of making them smaller.

## Revisit trigger

After 20 runs of the pilot, or with another model: compare the table with `model_calls` and `steps`.

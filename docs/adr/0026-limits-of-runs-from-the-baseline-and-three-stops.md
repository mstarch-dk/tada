# ADR-0026: Limits of runs from the baseline, and three stops that need only the database

- **Status:** Proposed
- **Date:** 2026-12-21
- **Changed:** 2026-12-28, TASK-31.7
- **Deciders:** Martin Starch, by merging it

## Context

An agent can loop, wait for ever or spend money without a result (threat [T29](../threat-model.md#t29-exhausted-budget-compute-or-reviewers)). Until now a run had limits of its own that were guesses (€5, 200 steps, one hour for a try), nothing limited all runs together, and the only stop did not prevent new runs. TASK-12.14 [Limits and stop switches] asks for limits from the costs that were measured, and for stops that work within 30 seconds, also without `api`.

What the [baseline](../research/baseline.md) measured, for one task with one try:

| Model | Runs | Cost: median, highest | Minutes: median, highest | Calls: median, highest | Longest time without an event |
| --- | --- | --- | --- | --- | --- |
| Mistral 5 Flash | 15 | €0.05, €0.40 | 11, 23 | 29, 102 | 7 min 45 s, the tests of market-radar |
| GLM 5.3 | 6 | €0.95, €1.38 | 18, 36 | 72, 79 | 4 min 14 s |
| Sonnet 5.5 | 2 | $0.40, $0.45 | 5, 7 | 24, 28 | 35 s |

The limits are for Mistral, with which the pilot begins. A merged pull request should cost at most €1.

## Decision

**A run waits until the worker lets it begin. Every decision about beginning, stopping and pausing is made in Postgres, one after the other.**

| Limit | Value | Reason |
| --- | --- | --- |
| Cost of a run, all tries together | €2 | Three tries at the highest cost of Mistral are €1.20. `model-gateway` also holds back the highest possible cost of a call before it sends it, up to about €0.50 with Sonnet |
| Unusual cost, which pauses the repository | €1 | 20 times the median of Mistral, 2.5 times its highest, and the goal for a whole pull request |
| Cost of all runs and of planning in 24 hours | €10 | Five runs at their limit, or about 200 usual tries. What active runs may still spend counts as spent. Planning has a limit of its own within it ([ADR-0050](0050-planning-asks-models-without-a-run-and-has-an-account-of-its-own.md)) |
| Runs at the same time | 2 | Each sandbox of market-radar may use 4 processors and 7.1 GB, and the server has 8 and 16 GB. See the note of 2026-12-24 |
| Steps in a try | 150 | 1.5 times the highest. The agent counts; after a quarter more `model-gateway` refuses |
| Time of a try | 45 min | Twice the longest of Mistral |
| Time without an event of the agent | 20 min | 2.5 times the longest silence, which was a test run |
| Time of a run | 4 h | Three tries of 45 minutes with three rounds of gates at about 25 minutes, and a start |
| Time without any sign of life, before the worker ends a run | 90 min | Longer than the gates need. The sandbox is over its own lifetime then |
| Failed runs in a row, which pause the repository | 3 | Mistral failed in none of 15 runs. If one of five fails, three in a row happen by chance in less than 1 of 100 |

1. **The limits are one row in the database,** and an administrator changes them on the server. A run keeps the limits that it was started with.
2. **At a limit the work stays available.** The patch of the agent is stored before its sandbox goes, also when the agent does not listen, and a person gets the work item with the reason. The person reads the patch with `orchestrator-worker patch`.
3. **There are three stops:** a run, a repository, and everything. The last two are also a pause, because otherwise the next run would take the place. A pause also holds back new pull requests on GitHub.
4. **A stop needs only the database.** From then on `model-gateway` refuses the run. On the server the command also removes the sandbox and blocks the Forgejo user itself, through the same interface as the worker, so neither `api` nor Temporal nor the worker has to run.
5. **Only an admin ends a pause;** an operator may stop.
6. **A run that a person stopped** does not count as a failure, and does not end a row of failures.
7. **tada tells about a pause where people already look:** `tada status`, `tada whoami`, `tada run`, and the log. No outside service gets anything.

*Note 2026-12-22, built: the budgets of definitions can lower the limits of a run and a try, and never raise them ([ADR-0041](0041-steps-hand-over-typed-artifacts-and-budgets-only-lower-limits.md)).*

*Note 2026-12-23: one exception to point 2. A patch above 20 MB does not leave the sandbox whole, because the worker and the storage hold it in memory. tada then keeps the patch without the largest files, and the reason of the run names these with their sizes (TASK-33.2 [Changes nobody can approve]).*

*Note 2026-12-22, decided and not built yet: items that were only too hard no longer pause a repository, and the unusual cost ends the run instead of pausing everything ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)).*

*Note 2026-12-23, built with TASK-33.1 [No model call paid twice]: a model call has one time limit of 10 minutes for all attempts together, and an agent waits 12. Before, the gateway could work for 30 minutes and OpenHands gave up after 11, so a run could pay for two equal calls at once. An equal request of the same step now gets the answer of the first call if nobody waits for that one any more. The gateway knows this from the closed connection, because two equal requests can also be meant. A call that reaches the 10 minutes counts with its highest cost. The times are in [calltime.go](../../internal/modelgateway/calltime/calltime.go), with their reasons.*

*Note 2026-12-24, built with TASK-33.3 [Sandboxes fit into the server]: the 8 GB for a sandbox were wrong. An agent on market-radar could use 10.9 GB, because its files are in memory too, and two of them more than the server has.*

- *Measured, without a new run of the tests: at most 0.6 GB for the tests of market-radar ([gvisor.md](../research/gvisor.md#the-checks-of-market-radar)), 0.5 GB for the agent ([openhands.md](../research/openhands.md)), 0.7 GB for the unpacked dependencies under gVisor, and 0.3 GB that OpenHands unpacks in /tmp. Together 2.1 GB. No complete run of an agent was measured as a whole. From now on the pilot records the peak of each sandbox (`tada_sandbox_memory_peak_bytes`).*
- *The limits of market-radar are now 2.5 GiB for processes and 2 GiB for the workspace, with 1 GiB each for /tmp and the home directory. With its forwarder a sandbox may use 7.1 GB, more than three times what was measured. Two fit on the server of 16 GB, so no larger one is needed.*
- *For any other project the numbers differ, so tada adds them up itself: a sandbox starts only when all of them together fit into the memory of the server, less 1 GiB for its system. Otherwise it waits, for at most an hour.*

*Note 2026-12-25, decided by the owner for 21.23 [General pipeline]: the unusual cost is €1.50, because a run with two reviews can cost €1 without any fault ([estimate](../research/general-pipeline.md#what-a-run-costs)). The limit of €2 for a run stays.*

## Consequences

- **GLM 5.3 would reach the unusual cost in about half of its runs,** and its costliest run fits below €2 only with one try. Raise the limits before using it.
- **Nobody is woken up.** A pause at night is seen in the morning; it costs nothing until then. Alerts by mail can use the same row later.
- **An active run blocks up to €2 of the day** although it usually costs a few cents. With two at once this matters only near the end of a day's money.
- **One lock for all decisions** limits how many runs can begin per second. That is far above what two at once need.
- **A stop loses what the agent changed since the last commit.** Waiting for the patch would keep the sandbox alive, and a stop must not depend on the agent.
- **Runs with a script instead of a model** take a place, but no money of the day.

## Alternatives considered

- **The limits in the workflow of Temporal.** Two workflows cannot see each other, and a stop would depend on Temporal.
- **Limits in environment variables:** a change would need a restart, and `api` and the worker could disagree.
- **Only the spending limit at the provider.** It stays as the last resort, but it stops every repository and comes late.
- **To keep the old guesses.** €5 is more than 100 times a usual run, so a loop would be noticed late.

## Check again

After 20 runs of the pilot, or with another model: compare the table with `model_calls` and `steps`.

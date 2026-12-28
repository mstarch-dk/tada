# ADR-0050: Planning asks models without a run, with a budget of its own

- **Status:** Proposed
- **Date:** 2026-12-28
- **Deciders:** Martin Starch

## Context

Until now, a model was only asked for a run: the work on one item, with steps, a sandbox and a budget. TASK-31.7 [Agent proposes acceptance criteria] asks a model before there is any work, and even before the item is stored. More of this will come. The owner expects a central planner that is responsible for several tasks that overlap, and asks models again and again.

The owner answered on 2026-12-28:

- The model reads only the texts of the item, not the repository.
- Planning gets a budget and an account of its own, over all tasks, with the item noted on what was spent for it.
- The connection must need no set-up for each run. It is there all the time.

Two things stood in the way. `model-gateway` answered only a step of an active run. And `api`, which the pages talk to, has no way to it, on purpose: it is the service that everybody can reach.

## Decision

1. **`orchestrator-worker` asks `model-gateway` directly, over a standing connection.** There is no run, step or sandbox for it. `api` writes the question into Postgres, the worker takes it within a second, and `api` reads the answer there. `api` gets no key and no new connection.
2. **The token names planning work instead of a run.** It has the same signature and ends as soon. Only `model-gateway` accepts it: no git, no tools, no packages.
3. **Planning has a bucket of its own.** Each piece of work is a row in `planning_work` with its kind, its repository, its own limit and, once known, its item. `model-gateway` checks four limits before each call: that of the work, that of all planning in 24 hours (`planning-cost`, €1 at first), that of everything in 24 hours (`day-cost`), and a pause.
4. **The bucket is part of the budget of the day, not on top of it.** So planning can never use up the money of the runs, and the total stays what the owner set.
5. **Only questions without tools go this way.** An agent that reads a repository or runs something needs a sandbox, and so a run.

## Consequences

- A person gets proposals after seconds, without the start of a sandbox.
- The page of an item shows what planning it cost. The cost of its runs stays apart. The attributes `planning.kind` and `item.id` are on the traces of `model-gateway`.
- A central planner can use the same table, token and budget with another kind. It is not part of this decision, and neither is a budget for each planner.
- **The worker now speaks to a model itself.** The answer is text from outside in the service that holds the signing key. So the worker only reads fixed fields from it as JSON, of limited size, and runs nothing. The failures of runs still ask from a sandbox ([ADR-0043](0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md)); they could change to this way later.
- Who takes over the worker can ask models without a run. It could do so before with a token for any run, so the budget is the barrier in both cases.

## Alternatives considered

- **A run for each question,** as for the reasons of failed runs. No new way to the models, but a sandbox starts for each question, an invented repository and item have to exist, and the cost is in the runs. It is the set-up for each run that the owner does not want.
- **`api` asks `model-gateway`.** One step less. But the service that the browser reaches would hold a key that spends money.
- **A service of its own for planning.** The cleanest separation, and one more thing to run, before anybody knows how much planning there will be. The code is in a package of its own, so it can move.
- **Only a limit for each question.** Then nobody sees what planning costs in total, and many small questions could use up the day.

## Revisit trigger

The first planner that works without a click; planning that needs tools or the repository; or `planning-cost` reached on several days.

# internal/planning

Asks a model about the backlog of tada (Think, Architect, Develop, Assure) itself, outside of runs. Today it does one thing: it proposes acceptance criteria when a person asks for them. [The guide](../../docs/guide/backlog.md#create-and-change-items) is for users, and [ADR-0050](../../docs/adr/0050-planning-asks-models-without-a-run-with-a-budget-of-its-own.md) says why there is no run, and why there is a budget.

## The way of a question

1. A page calls `ProposeCriteria`. `API` runs in `api`, cuts long texts and stores the question. It names an item, whose texts `api` reads itself, or brings the texts of one that is not stored yet.
2. `Keeper` in `orchestrator-worker` takes it within a second, checks again that it may be asked, and sends it to model-gateway with a token for this work alone.
3. The page looks once a second at `GetCriteriaProposals` until there is an answer, and shows it. When the person takes one over, the page changes the item as for any other edit. **Nothing in this package changes an item.**
4. For a new item, the page calls `TiePlanningToItem` after it was created, so that the cost counts for it.

## Rules

- **Nothing is asked without a click,** and each person has one open question at a time.
- **The texts can be hostile.** They are marked as data of others in the prompt, without known secrets. The model has no tools. Its answer is read into a criterion, a check and a question, each one line of limited length, and is only shown as text. A proposal without a check is left out.
- **Only the person who asked** reads the answer. Question and answer are deleted after a day; `planning_work` and the calls stay, for the cost.
- **Off until a model is set** for the role `criteria`. A repository whose runs are made up (`gateway_mode` is `fake` in its start settings) asks the script `proposes-criteria`.

## Add another kind of planning work

Use `Models.Ask` with a row in `planning_work` of a new `kind`. Budgets, pauses, the data level and the account for the item then count for it too. It is for questions without tools: who needs the repository needs a run.

## Tests

```bash
go test ./internal/planning      # the prompt, the answer
make planning-test               # on a real Postgres: rights, cost, hostile answers, and that no item changes
make gateway-test                # the budgets, in model-gateway
make dev-e2e                     # TestProposedCriteria: api, worker and model-gateway of the stack, with a script
```

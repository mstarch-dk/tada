# internal/planning

Asks a model about the backlog of tada (Think, Architect, Develop, Assure) itself, outside of runs. Today it does one thing: it proposes acceptance criteria when a person asks for them. [The guide](../../docs/guide/backlog.md#create-and-change-items) is for users.

## Why it is built this way

The decision is [ADR-0050](../../docs/adr/0050-planning-asks-models-without-a-run-and-has-an-account-of-its-own.md).

- **There is no run.** A question is asked before there is work, and even before the item is stored. More such questions will come, so nothing is set up for each: `orchestrator-worker` has a standing connection to model-gateway, and its token names planning work instead of a run and a step.
- **`api` asks no model.** It is the service that the browser reaches, so it holds no key that spends money. The question and the answer go through Postgres.
- **Planning has a budget of its own,** `planning-cost`, as a part of `day-cost`: it cannot use up the money of the runs, and the owner sees what it costs over all items. The page of an item shows its part, and the traces of model-gateway have `planning.kind` and `item.id`.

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

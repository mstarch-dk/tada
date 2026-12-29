# Set the models

tada (Think, Architect, Develop, Assure) takes the model of each role from settings that an administrator makes once, so nobody has to name one at a start. A role is the kind of agent, such as `implementer` or `planner`.

```bash
tada models set implementer claude-sonnet-5-5
```

| Command | What it does | Role |
| --- | --- | --- |
| `tada models` | The model of each role, who set it and when; and the models that tada knows, with their provider, their family and the data levels that allow them | viewer |
| `tada models set <role> <model> [<owner/name>]` | Sets it for all repositories, or for one, which comes first | admin |
| `tada models unset <role> [<owner/name>]` | Removes a setting | admin |

- **A change counts from the next run on.** Runs that exist keep their models, also those that wait.
- **An operator can choose another model for one run:** `--model <model>` for the role that does the main work, or `--model <role>=<model>`. The flag can stand more than once.
- **Items that begin by themselves use the same settings.** The page of the release says so if no run could begin with them. With the pipeline `work`, the role `reviewer` needs a model of another family than `implementer`, if [a review can be due](repositories.md#choose-when-the-reviewer-works).
- **The audit log records each change** as `model.changed`, with the person, the time and the model before.

**A start is refused before it costs anything** if:

- a role has no model
- the [data level](repositories.md#6-decide-who-may-see-its-code) of the repository does not allow a provider
- two agents that must be independent, such as a reviewer and the implementer, have models of one family

A reviewer that no policy asks for is no obstacle: the run begins without one.

## See which models did good work

The page **Models**, and the same as a command, show what became of the items that each model worked on:

```bash
tada scoreboard
```

For each role, type of work and model:

| Shown | Means |
| --- | --- |
| Accepted | The share of items whose change was merged and not reverted, of all items with a result. The interval says how wide the truth can be |
| Merged unchanged, or after an edit | Whether a person changed the code before the merge. *Update branch* on GitHub is no edit. For merges that tada cannot compare, it says "not known" |
| Closed, not finished | A person closed or rejected the last change, or the model gave none that passed |
| Cost and time for each accepted item | All its work divided by the accepted items: failed runs, further tries and reviews are in it. The time is that in which tada worked, without waiting |
| Not in the share | Items that are still open, ended with a question or had nothing to do; failures whose cause nobody has said; and what tada, a provider, the environment or an unclear item caused |

- **Models get different items, so easy work flatters one of them.** Take a difference seriously only if the intervals are far apart and the items were alike.
- **A ranking needs two models with at least 10 items each** for the same type of work. It lists the most accepted and the cheapest, and says when the first two are too close.
- **An accepted change counts for the implementer.** A model that failed on the item before keeps its failure and its cost.
- **A failure without a cause makes the interval wider.** [Say why runs failed](../guide/runs.md#why-runs-fail) with `tada failures check` before you compare.
- **It looks back 180 days,** as long as tada keeps a run. `--days` sets another time, and `<owner/name>` one repository.
- **Each version of a model has its own row.** Some providers, such as OpenScale, change the model behind a name. The new version starts without results, because the old ones say nothing about it.
- **It never changes a model.** You do, with `tada models set`.

Below, **Providers** shows how the calls went: failures, retries, time, use of the cache and cost, for each provider and for each of its models. A provider can fail often although its models are good, and the other way round. Two limits of the cost:

- It is what the price list says, without VAT and fees. OpenScale adds about 11 % if you pay by card.
- A failed attempt counts as free, also if the provider charges for it.

Runs with a script or a recording in place of a model do not count. How everything is counted is in [internal/scoreboard](../../internal/scoreboard/README.md).

## Let a model say why runs failed

Fixed rules know why some runs [failed](../guide/runs.md#why-runs-fail). For the others tada can ask a model, which is off until you set one:

```bash
tada models set classifier mistral-5-flash
```

- **It costs money:** at most €0.20 for each failed run that no rule knows, once, and within the limit for 24 hours. It also asks about older runs, one each minute at most.
- **The model reads** the item, the reason, and what the gates and the agent said about the run. The data level of the repository decides which model may.
- **`tada models unset classifier`** stops it. Then a person classifies these runs.

Why it works this way is in [ADR-0043](../adr/0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md).

## Let a model propose acceptance criteria

People can ask a model for the [acceptance criteria](../guide/backlog.md#create-and-change-items) of an item. This is off until you set one:

```bash
tada models set criteria claude-sonnet-5-5
```

- **It costs money, but only after a click:** at most €0.20 for each question.
- **Planning has a budget of its own:** €1 in 24 hours for all repositories together, as a part of the limit for everything. `tada status` shows what is used, and an administrator [changes it](../runbooks/stop-runs.md#change-a-limit) as `planning-cost` on the page **Limits**. When it is used up, nobody can ask, and the runs go on.
- **The model reads** the title, the description and the criteria of the item, and its epic. The data level of the repository decides which model may, and a pause holds it back.
- **`tada models unset criteria`** stops it.

Why planning has its own budget, and how it works, is in [internal/planning](../../internal/planning/README.md#why-it-is-built-this-way).

# internal/scoreboard

Says which models did which work in tada (Think, Architect, Develop, Assure), how much of it was accepted, and what that cost. `api` serves it to `tada scoreboard` and to the page *Models*. It only reads, and never changes a model. [How to read it](../../docs/admin/models.md#see-which-models-did-good-work) is for administrators.

## What is counted

**One item, for one version of a model in one role.** It is judged only by the runs of that version on it, so a model that failed before another one succeeded keeps its failure and its cost. The type of work is the one that a person confirmed for the run.

| Role | Which steps | Accepted means | Cost and time |
| --- | --- | --- | --- |
| `implementer` | Agents that make the change | Merged, and not reverted | The whole run, with gates, reviews and further tries |
| `reviewer` | Agents that leave findings | The same, for changes that it looked at | Only its own steps |
| `planner` | Agents of `planner` and `rework` | A person approved the plan. It counts for the last model that changed it | The whole run |

**The last run that says something about the model decides,** and a merge always does:

| Result | When |
| --- | --- |
| Merged unchanged, after an edit, or not known | `outcome_metrics.code_edited`, from [internal/promotion](../promotion/README.md). A change that a person made [after a takeover](../pipeline/README.md#a-takeover) counts as an edit too (`takeovers.landed_at`) |
| Reverted | A certain revert or `Caused-by`, at any time after the merge |
| Closed | A person closed the pull request, rejected the change, or declined the plan |
| Not finished | The run failed, and the class of the failure has the cause `model`, for this role |
| *Open* | The run works, or its change waits |
| *Ended for a good reason* | A question, a proposal to split, nothing to do, or a plan that another model went on with |
| *Not known* | The run failed, and nobody has said why, or a model only proposed that it was not a model |
| *Apart* | Settled that the item, tada, a provider, the environment or the model of the other role caused it; stopped by a person; or tada took the change back, such as when it no longer fitted on `main` |

**A version is a model of its own.** Some providers change the model behind a name, and `model_calls.model_version` says which one answered ([internal/modelgateway](../modelgateway/README.md#the-version-of-a-model)). A new version starts without results. If it changed during a run, the last one counts for the whole run. "Version not known" stands for runs whose calls have none, although the provider names versions.

Those in italics are not in the share. The causes are those of [internal/failures](../failures/README.md).

**Left out:** runs with a script or a recording in place of a model, evaluations, and items without a run in the time that was asked for. Of an item with one, all runs count, also older ones. A run that failed before an agent worked belongs to no model; `tada failures` shows it.

## The figures

- **Share of accepted items:** with the 95 % interval of Wilson. Its lower end takes each failure without a known cause as one of the model, and its upper end as accepted.
- **Cost and time for each accepted item:** everything that all its items took, also those that were not accepted, divided by the accepted ones. Open items and runs that stand apart are not in it. The interval is a bootstrap over the items, with fixed random numbers, so the same data gives the same figures. With fewer than 10 items with a result there is none, because it would look too certain.
- **Ranking:** only implementers, for each type of work, and only with two models that have at least 10 items with a result. The order is that of the worse end of the interval, and it says when the first two overlap.

The definitions are defaults, with their reasons in the questions of TASK-21.25 [Scoreboard of models].

## Providers

One provider can serve several models, so its failures and the quality of a model are shown apart. For each provider in total, and for each of its models and versions, `ListUseOfProviders` counts the calls that reached it: failures because of the provider (no answer, status 408, 429 or 5xx, as the rule `provider-outage` in [internal/failures](../failures/README.md)), other failures, retries, the median time of an answer, the share of input from the cache, and the cost. Evaluations and questions of tada count here too. Calls that `model-gateway` refused itself do not.

**What it cannot show:** which model is better on the same work, because models get different items. TASK-21.28 [Comparison] is for that. Runs are deleted 180 days after their last use ([ADR-0027](../../docs/adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md)), and their results with them.

## Tests

```bash
go test ./internal/scoreboard   # what each end means, the figures and the ranking
make scoreboard-test            # the query on a real Postgres, and the command
```

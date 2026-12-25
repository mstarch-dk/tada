# Set the models

tada (Think, Architect, Develop, Assure) takes the model of each role from settings that an administrator makes once, so nobody has to name one at a start. A role is the kind of agent, such as `implementer` or `planner`.

```bash
tada models set implementer claude-sonnet-5-5
```

| Command | What it does | Role |
| --- | --- | --- |
| `tada models` | The model of each role, who set it and when, and the models that tada knows | viewer |
| `tada models set <role> <model> [<owner/name>]` | Sets it for all repositories, or for one, which comes first | admin |
| `tada models unset <role> [<owner/name>]` | Removes a setting | admin |

- **A change counts from the next run on.** Runs that exist keep their models, also those that wait.
- **An operator can choose another model for one run:** `--model <model>` for the role that does the main work, or `--model <role>=<model>`. The flag can stand more than once.
- **Items that begin by themselves use the same settings.** The page of the release says so if no run could begin with them. With the pipeline `work`, the role `reviewer` needs a model of another family than `implementer`.
- **The audit log records each change** as `model.changed`, with the person, the time and the model before.

**A start is refused before it costs anything** if:

- a role has no model
- the [data level](repositories.md#6-decide-who-may-see-its-code) of the repository does not allow a provider
- two agents that must be independent, such as a reviewer and the implementer, have models of one family

## Let a model say why runs failed

Fixed rules know why some runs [failed](../guide/runs.md#why-runs-fail). For the others tada can ask a model, which is off until you set one:

```bash
tada models set classifier mistral-5-flash
```

- **It costs money:** at most €0.20 for each failed run that no rule knows, once, and within the limit for 24 hours. It also asks about older runs, one each minute at most.
- **The model reads** the item, the reason, and what the gates and the agent said about the run. The data level of the repository decides which model may.
- **`tada models unset classifier`** stops it. Then a person classifies these runs.

Why it works this way is in [ADR-0043](../adr/0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md).

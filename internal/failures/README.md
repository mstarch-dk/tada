# internal/failures

Says why a run of tada (Think, Architect, Develop, Assure) failed, and whose cause it was. So a failure of tada or of a provider does not count against a model, and the most frequent causes show what to improve. The picture is in [pipeline.md](../../docs/architecture/pipeline.md#why-a-run-failed), and [Why runs fail](../../docs/guide/runs.md#why-runs-fail) is for users.

`Keeper` works in `orchestrator-worker`, beside the workflows. It looks at every run that has ended as failed, also those from before it existed, and changes nothing in a run.

1. **Rules** ([rules.go](rules.go)) name what is certain.
2. **A model proposes** a class for the rest ([question.go](question.go)), if an administrator has set one: `tada models set classifier <model>`. Without one, step 3 follows.
3. **A person** looks at a sample, at what nobody could name, and at each proposal that frees a model of the blame: `tada failures check`. Their word counts, and the last one if there are several.

## What is stored

| Table or view | What it has |
| --- | --- |
| `failure_classes` | The classes, and the cause of each: model, item, tada, provider or environment. Only a migration changes them |
| `run_classifications` | Each class that a rule, a model or a person gave a run, with the step of the agent that it counts for. Nothing is changed or deleted before the run is |
| `failure_checks` | Failed runs that no rule knew, and whether a model was asked |
| `run_classes` | The class that counts for each run. `settled` is false for a proposal that frees a model, until a person has said the same. A comparison of models should wait for that |
| `run_results` | What came of each run that ended: `change`, `plan`, `question`, `split`, `not_needed`, `draft`, `stopped` or `failed` |

**Ends that are no failure** are in `runs.end_kind`: a question, a proposal to split the item, nothing to do, and a draft. The database refuses them for a run with the status `failed`. Whoever builds such an end calls `runcontrol.FinishAs`, or `FinishWith` if the work item changes too. The first three come from the [plan of the agent](../pipeline/README.md); the draft does not exist yet. A run whose last agent a person interrupted counts as `stopped`.

## Add a rule

Add it to `Rules`, at its place in the order, with a name that was never used, and a case in `TestFind`. The worker then looks again at every run without a class.

- **A rule reads only what tada and model-gateway noted**: why the agent stopped, how its last call ended, and the beginning of the reason, which tada wrote. Never read words of an agent, a repository or a gate. Otherwise a run could choose whose fault it was.
- **Only certain causes get a rule.** Three tries that the gates refused can be the fault of the item, the model or a gate, so there is none.
- If a rule looks for a text, add it to `TestTexts`, which fails when somebody changes the text at its place.
- The code of a change can break the sandbox of a gate. That looks like an error of tada, so `could-not-go-on` leaves out runs that ended in the gates.

## The question to a model

- **It is a run of its own** in a repository that exists only in the database, such as `failures:eu`, because model-gateway answers only runs. It has the data level of the repository that it is about, so the same models are refused. If that level changes before the question is sent, the new one counts. No list shows it.
- **It leaves from a sandbox** that reaches only model-gateway ([askmodel](../askmodel/askmodel.go)).
- **Its cost is limited:** €0.20 for a question, once for each run whatever happens, and within the limit for 24 hours. A pause of the repository or of everything holds it back.
- **The model reads** the reason, the item, the failed gates and the closing notes, without known secrets, up to 16,000 characters. All of it is marked as data of others, because an agent or a stranger can have written it. It has no tools. Its answer can only be a class that exists, a reason or *unsure*.
- A run with a made-up model asks the script `failure-class`, and a replayed run asks nobody.

A text can still talk the model into a wrong class. That is why a proposal that takes the blame off a model does not count before a person confirms it.

## Tests

```bash
go test ./internal/failures      # rules, the prompt, the answer
make failures-test               # on a real Postgres, with a made-up sandbox, and the commands
make dev-e2e                     # TestFailureClass: worker, sandbox and model-gateway of the stack
```

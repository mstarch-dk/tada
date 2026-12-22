# ADR-0030: Eval cases live in a private repository that tada cannot read

- **Status:** Proposed
- **Date:** 2026-12-22
- **Deciders:** Martin Starch, by merging it. That new cases are in a private repository was decided on 2026-12-22

## Context

Phase 2 is decided by [criterion 1](../research/success-criteria.md#the-criteria): how many wrong patches a review stops on a set of patches whose faults are known. An eval case is such a patch with its task, the commit it was made for, the checks that prove the fault, and the verdict.

Whoever knows the verdicts can pass without being good. An agent could look them up, a model could be trained on them, and a prompt could be tuned to them. That is threat [T17](../threat-model.md#t17-tampering-with-definitions-gates-or-eval-cases): agents and gates may never read eval cases. This repository is public, and so are the 17 cases of the baseline: their defects are in [baseline.md](../research/baseline.md), and the corrections are in the history of market-radar. New faults can still be kept secret, but only if they are never written down here.

## Decision

**Eval cases and hidden checks live in a private repository on GitHub. Only the owner reads it, with their own login, on their own machine. tada has neither its address nor a credential for it. This repository has only the harness and a public fixture suite.**

### Where things are

| What | Where | Who can read it |
| --- | --- | --- |
| Patches, guard checks, verdicts and reasons of real cases | The private repository | The owner, and a coding session that the owner starts for this work |
| The harness, the prompt of a reviewer, the suite on the fixture go-stockroom | This repository, `internal/evals` and `evals/` | Everybody |
| A copy of the suites that were run, with tasks, patches, verdicts and results. Of a guard check only its command and hash | `eval_*` in the Postgres of the machine that runs the evaluation | `tada_migrator`, which is who installs. **Not `tada_service`,** so no service of tada |
| Totals of a run against the targets | Research documents here | Everybody. No name, fault or patch of a case that is not public already |

### How an evaluation runs

1. `tada eval run <directory>` reads a suite from a checkout that the owner made. It is not a command of `api` or a job of the worker, because these would then need a credential for the cases. It runs on a development machine, **never on the pilot's servers.**
2. A reviewer gets the task, the patch and the version before the patch. It never gets the name of the case or the suite, the verdict, the reason or a guard check. Its code gets them as a type without these fields.
3. Its sandbox reaches only `model-gateway`: no internet, no git host, no package mirror. The gates as a pipeline reach none of these either: they run without the right to pull packages. So the public answers of the 17 cases are out of reach too, except for what a model learned in training.
4. A model provider gets the task and the patch of a case when a run is live or recorded. It never gets the verdict. This is allowed only where [ADR-0017](0017-approve-mistral-for-public-and-private-code.md) and the data level allow the code itself. Recorded prompts and answers are in the object storage of the same machine.

### Credentials

- **The private repository is never a product or a staging repository of tada.** The GitHub App of [ADR-0025](0025-a-small-private-github-app-is-tadas-only-credential-for-github.md) is installed for selected repositories, and this one must not be among them.
- It has no deploy key, no Actions that run code of others, and no collaborator but the owner.
- `make dev-e2e` tries each credential of a run, a gate and a service on a private repository, and each is refused.

### How a new fault is added

1. **Do not describe it in public:** not in an issue, a pull request, a commit message, a Backlog task or a document of this repository or of the product. The correction in the product says what is right now, as for any other bug. If that gives the fault away, add the case only for as long as nobody has measured with it, or accept that it is public and say so in the case.
2. In a checkout of the private repository, make a directory with the task, the patch, the commit it was made for, the verdict with the reason, and a guard check: a test that passes on right code and fails with the patch.
3. `tada eval check <directory>` proves it: the patch applies to that commit, and the guard checks fail for a wrong patch and pass for a right one.
4. Commit it there. The hash of the suite changes, so results before and after cannot be mixed up.
5. Here, a task or a document may say **how many** cases were added, and nothing else.

A case is retired, and may then be described in public, when no later decision will be measured with it.

## Consequences

- An evaluation needs the owner's machine and login. No schedule and no CI can run the real cases; they run only the fixture suite.
- tada cannot turn a run into an eval case by itself, as [plan v3](../../plans/01-platform-plan-v3.md) wants for phase 4. It can prepare the files, and the owner commits them.
- The targets of criterion 1 are in the code of the harness and not in a suite, so that a suite cannot lower them.
- **The 17 public cases stay weak evidence.** Keeping them in the private repository puts all cases in one place, and does not make them secret.
- The secret depends on the owner's machine. A coding agent that works there with the owner's rights can read the checkout. Keep it outside the directories of other projects.
- Changed: [schema.md](../architecture/schema.md), [environments.md](../environments.md), and T17 in the [threat model](../threat-model.md).

## Alternatives considered

- **In this repository, encrypted:** the key would have to be on the same machine anyway, and a mistake is public for ever.
- **In this repository, on a protected path:** protects against changes and not against reading.
- **In the object storage of tada, read by the worker:** convenient for schedules and the UI, but then a service that runs agents and gates holds the answers. The threat model asks for the opposite.
- **A role of its own in Postgres for evaluations:** one more password on every server, for tables that are filled only on a development machine. Worth it when a second person runs evaluations.

## Revisit trigger

- Somebody other than the owner has to run evaluations, or they have to run on a schedule.
- Phase 4 builds the step from a run to an eval case.
- A case that was secret is found in public, or in the answer of a model.

# ADR-0043: The owner sets a model for each role, and the start fixes them for the run

- **Status:** Proposed
- **Date:** 2026-12-23
- **Deciders:** Martin Starch (owner)

## Context

Every start needed `--model`, although nobody who starts a run has a reason to think about models ([story 15](../user-stories.md#15-not-have-to-choose-a-model)). The start by itself had its model in a setting of its own.

[ADR-0030](0030-a-small-definition-language-of-four-kinds-and-seven-steps.md) wants a reviewer of another model family than the implementer. The validator could only show this for models that a definition names, so it refused a reviewer beside a model that is chosen at the start. The general pipeline of [ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md) needs both: several agents with different models, and models that the owner can change without a new version of the definitions.

## Decision

An administrator sets a model for each role, for all repositories or for one. The start of a run chooses the model of each of its agents, checks them together, and stores them with the run.

1. **The first of these that exists counts:** what the operator chose for this run, the setting for the repository, the setting for all repositories, `model.primary` of the definition. If there is none, the start is refused and names the role.
2. **The choice is made once, when the run is created,** by a person or by itself. It is in `runs.settings`, so a later change of a setting touches neither a run under way nor one that waits.
3. **All checks come before the run exists,** so before anything costs money: the model is known, the data level of the repository allows its provider, and no two agents have models of one family where a definition forbids it. The worker checks again when the run begins, because its definitions can be newer than those of `api`.
4. **The rule about families moves from the definitions to the start.** The validator still refuses two models of one family that a definition names. It no longer refuses a model that is chosen later, because the start checks the real ones. A `reviewer` stays independent of the `implementer`, whether its definition says so or not. A model of an unknown family is not independent of any other.
5. **An operator can choose other models for one run:** `--model <model>` for the main role, which is the `implementer`, or the first agent of a pipeline without one, and `--model <role>=<model>` for any role. The checks of point 3 hold for them too.
6. **A change is an entry in the audit log,** `model.changed`, with the person, the time, and the model before. Only an administrator can make it. An assistant can read the settings and not change them.
7. **`auto-start` has no model any more.** It switches the start by itself on, and the models come from the same settings. The release page says so when no run could begin with them.

Each call is checked by `model-gateway` as before, for data level, price and limits, and the token of a step allows only the model of its role. The manifest names the model of each step.

## Consequences

- **A better model is one command,** `tada models set implementer <model>`, and no new signed version of the definitions.
- **A setting that breaks the rule about families is accepted when it is made,** because whether it does depends on the pipeline and on the other roles, which can change in any order. The next start is refused, and says which two models are of one family.
- **There is no fallback yet.** A definition with `fallback` is refused before a run begins. Otherwise a reviewer could get the family of the implementer in the middle of a run.
- **The migration keeps what was set.** The model of `auto-start` becomes the setting of the role `implementer` for that repository.
- **An installation without settings starts nothing without `--model`,** as before. Setting the models once is part of its set-up.
- [pipeline.md](../architecture/pipeline.md) and [schema.md](../architecture/schema.md) change.

## Alternatives considered

- **Models in the definitions only.** The definitions are signed by the owner for each version, and are the same for all repositories. A change of a model would need a release, and a repository with a stricter data level its own pipeline.
- **A choice at the start of each step.** A change would then work at once, but a run could change its model between two tries, and the rule about families could fail after the implementer was paid.
- **A setting in a file on the server.** It has no person and no time, and `api` and the worker would each read their own copy.
- **Refuse a setting that breaks the rule about families.** Then the owner could not exchange the models of two roles, because each first step is refused.

## Revisit trigger

- A provider fails often enough that runs need a fallback.
- The scoreboard of TASK-21.25 [Scoreboard of models] shows that one role needs different models for different kinds of work.

# ADR-0043: The owner sets a model for each role, and the start fixes them for the run

- **Status:** Accepted
- **Date:** 2026-12-23
- **Changed:** 2026-12-29, TASK-21.38
- **Deciders:** Martin Starch

## Context

Nobody who starts a run has a reason to think about models ([story 15](../user-stories.md#15-not-have-to-choose-a-model)). But a pipeline has several agents with different models, the reviewer must be of another family than the implementer ([ADR-0030](0030-a-small-definition-language.md)), and the owner should be able to change a model without a new version of the definitions.

## Decision

**An administrator sets a model for each role, for all repositories or for one. The start of a run chooses the model of each of its agents, checks them together, and stores them with the run.**

1. **The first of these that exists counts:** what the operator chose for this run, the setting for the repository, the setting for all repositories, `model.primary` of the definition. If there is none, the start is refused and names the role.
2. **The choice is made once, when the run is created,** by a person or by itself. It is in `runs.settings`, so a later change of a setting touches neither a run under way nor one that waits.
3. **All checks come before the run exists,** so before anything costs money: the model is known, the data level of the repository allows its provider, and no two agents have models of one family where a definition forbids it. The worker checks again when the run begins.
4. **The start checks the rule about families** for the agents that the run can use, and asking for a review later checks it again. It knows the real models. The validator refuses only two of one family that a definition names itself. A `reviewer` stays independent of the `implementer`, whether its definition says so or not. A model of an unknown family is not independent of any other.
5. **An operator can choose other models for one run:** `--model <model>` for the main role, which is the `implementer`, or the first agent of a pipeline without one, and `--model <role>=<model>` for any role. The checks of point 3 hold for them too.
6. **A change is an entry in the audit log,** `model.changed`, with the person, the time, and the model before. Only an administrator can make it. An assistant can read the settings and not change them.
7. **Items that tada starts by itself use the same settings.** The release page says so when no run could begin with them.

Each call is checked by `model-gateway` as before, for data level, price and limits, and the token of a step allows only the model of its role. The manifest names the model of each step.

## Consequences

- **A better model is one command,** `tada models set implementer <model>`, and no new signed version of the definitions.
- **A setting that breaks the rule about families is accepted when it is made,** because whether it does depends on the pipeline and on the other roles, which can change in any order. The next start is refused, and says which two models are of one family.
- **There is no fallback yet.** A definition with `fallback` is refused before a run begins. Otherwise a reviewer could get the family of the implementer in the middle of a run.
- **An installation without settings starts nothing without `--model`.** Setting the models once is part of its set-up.

## Alternatives considered

- **Models in the definitions only.** The definitions are signed by the owner for each version, and are the same for all repositories. A change of a model would need a release, and a repository with a stricter data level its own pipeline.
- **A choice at the start of each step.** A change would then work at once, but a run could change its model between two tries, and the rule about families could fail after the implementer was paid.
- **A setting in a file on the server.** It has no person and no time, and `api` and the worker would each read their own copy.
- **Refuse a setting that breaks the rule about families.** Then the owner could not exchange the models of two roles, because each first step is refused.

## Revisit trigger

- A provider fails often enough that runs need a fallback.
- The scoreboard of models (21.25 [Scoreboard of models]) shows that one role needs different models for different kinds of work.

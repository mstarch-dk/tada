# ADR-0017: Approve Mistral for public and private code

- **Status:** Accepted
- **Date:** 2026-12-19
- **Deciders:** Martin Starch

## Context

[ADR-0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) approves Anthropic and Hetzner. Martin Starch wants Mistral too. The reason is the [baseline](../research/baseline.md#comparison-of-the-models): Mistral 5 Flash gave a usable patch for all twelve tasks it ran, for €1.01 in total. Four of them needed a correction, and three of those gave wrong results in some case. GLM 5.3 on Hetzner needed €4.91 for four of these tasks, failed two of them, and is paused.

One term differs from the other two providers. Mistral 5 Flash is a public preview, and Mistral may train on everything sent to a preview, whatever the opt-out or the retention setting ([provider-terms.md](../research/provider-terms.md#mistral)). Anthropic and Hetzner do not train on the data.

## Decision

**Mistral is an approved provider at the data levels `standard` and `eu`, for public and private code. The owner accepts that Mistral may train on code sent to its preview models, at both levels.**

| Level | Route to Mistral | Conditions |
| --- | --- | --- |
| `standard` | Any endpoint | An API key made for tada, with a spending limit at Mistral. The switch against training is on, for the models where it works |
| `eu` | Only `api.eu.mistral.ai`, which runs the model in the EU and EFTA countries and costs 10 % more | As above. Before the first use, check that the endpoint has the model |

**This changes what `eu` means.** In ADR-0004 it stands for processing in the EU *and* no storage of content. For Mistral only the first part holds: preview models are excluded from zero retention. So `eu` now says where the code is processed, and no longer that nothing is kept. Hetzner still stores nothing.

Everything else in ADR-0004 stays in force. For private code, these rules matter most:

- **A new repository has the level `none`.** Its code goes to no provider until its owner sets another level, with name, date and reason.
- **Setting `standard` or `eu` now includes Mistral and its training.** The owner of the repository must know this when setting it. **No level except `none` keeps code out of training.**
- **Some code stays out,** whatever the owner of tada prefers: code with production or customer data, with secrets, or under a contract that forbids sending it to a subcontractor.

## Consequences

- Mistral 5 Flash can run tasks on every repository at `standard`, and at `eu` if the EU endpoint has it. Which model is the default is decided from the results of the baseline, not here.
- **Training cannot be undone.** What Mistral has used stays in its models, also if the level changes later or a repository becomes private.
- There is no level for "any provider that does not train". If a repository needs that, a new level is needed, in a new ADR.
- A repository at `eu` gets a second provider next to Hetzner. That gives it a fallback, and a second model family for the independent reviewer, which ADR-0004 was missing.
- `model-gateway` must use the EU endpoint for `eu`, and must not fall back to the default one. Function calling works there; agents, batches and files do not.
- Issues, transcripts and memories have the level of their repository, so they can go to Mistral too. So can a security fix that is not released yet.
- `model-gateway` gets a third provider, and a translation that [ADR-0003](0003-run-agents-with-the-openhands-agent-server.md) did not expect: Mistral does not accept Anthropic's Messages format, and the support for Mistral in OpenHands removes earlier thinking. The baseline has a tested translation in `dev/baseline/mistral.go`.
- A preview can change or disappear without much notice. The gateway needs a second model to fall back to, and recorded results name the date.
- Our tasks can end up in Mistral's later models. They can then no longer be used to evaluate those models.
- market-radar keeps the level `standard` ([ADR-0014](0014-market-radar-is-the-pilot-repository.md)).
- Changed with this decision: a note in the plan, the system context in `docs/architecture/README.md`, `docs/architecture/services.md`, and T09 in the threat model.

**Not known yet:** whether the EU endpoint has Mistral 5 Flash. The price list names a regional price for it, but no list of models per region was found. Also not known: how long and where Mistral stores requests by default, where the default endpoint processes them, and whether models that are not previews are used for training by default.

## Alternatives considered

- **Approve Mistral for public code only, with a new level `public`:** proposed first, because private code could not end up in a model then. The owner decided on 2026-12-19 to include private code. This is also simpler: no new level.
- **Approve Mistral for `standard` only:** `eu` would keep its meaning, and would remain a level without training. The owner decided to include `eu`.
- **An exception for market-radar only,** as for the baseline: every further repository would need its own exception, and the gateway a list of names instead of a rule.
- **Wait until Mistral 5 Flash is no longer a preview:** the training clause would probably go away. The date is not known, and phase 1 would start with a weaker or more expensive model.

## Revisit trigger

- Mistral 5 Flash stops being a preview, or Mistral changes its terms.
- A repository must be kept out of training, but needs a model.
- The EU endpoint does not have the model that is used.
- tada gets users or repositories of people other than the owner.
- Later results show that Mistral 5 Flash is not good enough.

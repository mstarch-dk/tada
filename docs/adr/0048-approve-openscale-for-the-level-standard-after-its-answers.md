# ADR-0048: Approve OpenScale for the level standard after its answers

- **Status:** Proposed
- **Date:** 2026-12-26
- **Deciders:** Martin Starch

## Context

[OpenScale](https://openscale.so) sells open models of several makers, such as DeepSeek, Z.ai, Qwen and Moonshot, behind one API and one key. DeepSeek V4.1 Flash costs $0.06 for a million input tokens and $0.24 for a million output tokens. That is about a third of the input price and less than half of the output price of Mistral 5 Flash. A new model family also gives the independent reviewer more choice ([ADR-0037](0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md)).

[ADR-0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) asks for an accepted data processing agreement before a provider may see code. For OpenScale none was found, and neither was the region or the names of its serving partners ([provider-terms.md](../research/provider-terms.md#openscale)).

It also differs from the other providers in two ways: one provider serves many models, and the model behind a name can change. On 2026-12-15 the name `deepseek/deepseek-v4.1-flash` moved to version 1214, and the older versions were retired a day later.

## Decision

**OpenScale becomes an approved provider for `standard` when it has answered the questions below and the owner has accepted this ADR. Until then its models are built in, and closed.**

Closed means that their routes in `model-gateway` have no data level. No repository can use them, also if there is a key.

| Condition for `standard` | Reason |
| --- | --- |
| The answers are in provider-terms.md, and the owner accepts them | ADR-0004 |
| The account is on *Private + ZDR*, without the two settings that keep data | The default stores requests and answers for 30 days |
| A pay-as-you-go key made for tada, with a spending limit | *Unlimited* plans are only for personal use |
| Only models that are registered one by one | A new model of OpenScale opens nothing by itself |
| No *abliterated* models | They are changed so that they refuse less |

**Never `eu`,** as long as OpenScale names no region.

**Models are chosen and measured one by one:**

- **The provider** has the key, the terms, the limits and the failures.
- **The model** has a price, data levels and a family. The family is that of its maker, so GLM at OpenScale and GLM at Hetzner are not independent of each other.
- **The version** is what quality is measured on. `model_calls` records it, and the scoreboard gives each version a row of its own.

DeepSeek V4.1 Flash is the only model at the start.

### Questions to OpenScale

1. Is there a data processing agreement, and how is it accepted?
2. In which countries are requests processed, and can this be limited to the EU?
3. Who are the serving partners and other subprocessors, and which of them serves DeepSeek V4.1 Flash?
4. The privacy policy says in section 5 that no content is kept where a model runs, and in section 4 that the policies of the model providers govern it. Which one holds?
5. How can a caller see which version answered? Does `hugging_face_id` in `/v1/models` always name it?

## Consequences

- When this is accepted, **every repository at `standard` may send code to OpenScale**, also those that have the level already. Which model works is still the choice of an administrator.
- Results of an older version no longer count for the new one. After a change of version, a ranking needs 10 items again.
- The version comes from the public catalog of OpenScale, which does not promise it. Calls close to a change can be recorded with the version before.
- A change of version can make a model better or worse without anybody at tada doing something. A pinned version is no way out: both of DeepSeek's were retired at once.
- Another model of OpenScale needs an entry in the gateway and a family, and no new ADR, if its terms are the same.
- OpenScale promises no availability. A run whose provider fails does not count against the model.
- With the approval, change the system context and the posters in `docs/architecture/`, T09 in the threat model, and `docs/admin/repositories.md`.

## Alternatives considered

- **Approve it now, without an agreement:** the owner could accept that, as for the training by Mistral. But the questions cost little, and code that was sent cannot be taken back.
- **A new data level for public code only:** would fit a provider with weak terms. It needs a migration and one more thing to understand, for a provider that may well give good answers.
- **DeepSeek directly:** one party less sees the code. Its terms were not examined.
- **One row in the scoreboard for all versions:** gets to a ranking sooner, but mixes models that are not equally good.

## Revisit trigger

- OpenScale answers, or changes its terms or prices.
- OpenScale offers a region in the EU.
- The catalog no longer names the version.

# ADR-0004: Model providers: API keys only, and a data level per repository

- **Status:** Accepted
- **Date:** 2026-12-18
- **Changed:** 2026-12-28, TASK-34.2: contains the approval of Mistral, which was ADR-0017
- **Deciders:** Martin Starch

## Context

tada sends source code to model providers from automated runs. Three things must be clear before that: whether the terms allow it, which credentials tada may use, and which code may go where. The evidence, with quotes and dates, is in [provider-terms.md](../research/provider-terms.md). It is an engineer's reading and not legal advice.

## Decision

**tada uses only API credentials that belong to its operator, and keeps them in the model gateway. Every repository has a data level that says which providers may see its code. The default is none.**

### Credentials

1. **API keys or cloud credentials only.** Logins of consumer subscriptions (Claude Pro or Max, ChatGPT, a personal Google account) are never used in tada, also not in local development through the gateway.
2. **Only the gateway has them.** Sandboxes get run tokens.
3. **One key per provider and environment,** with a spending limit at the provider, rotated at least every 90 days.
4. **Only paid services.** Unpaid tiers can use the data for training.
5. **The gateway does not hide what it is.** It sends no false client name, and does not spread requests over keys or accounts to get around a limit.

### Data level per repository

| Level | Code may go to | For |
| --- | --- | --- |
| `none` (default) | No provider. Only the `fake` and `replay` modes work | Every new repository, until the owner decides |
| `eu` | Routes that process in the EU or EFTA | Code that should be processed there |
| `standard` | All approved providers, also outside the EU, which may store it for up to 30 days, and Mistral's preview models without that limit | Public code, and private code for which the owner accepts this |

**No level except `none` keeps code out of training,** and `eu` does not promise that nothing is stored. Both follow from Mistral's preview models, see below. Whoever sets a level must know this.

- **Who sets it:** the owner of the repository, as an administrator of tada, with a reason, by `tada repositories level`. An agent and an assistant cannot. Each change is in the audit log.
- **What must be true for `eu` or `standard`:** the secret scan is clean; no production or customer data is in the repository; no contract forbids sending the code to a subcontractor; the data processing agreement with each provider is accepted.
- **How it is enforced:** the gateway reads the level through the run token and refuses any other route before it sends anything. This covers every agent, reviewers and evaluations included. A fallback never leaves the level. The run manifest records the level and the route.
- **Derived data keeps the level** of its repository: items, transcripts, memories, evaluation cases, and a security fix that is not released yet. If a run uses several repositories, the strictest level applies.
- **A stricter level** stops new requests at once. Data that a provider already has stays there until its storage period ends, and what was used for training stays for good.

**The row in tada's database is the source of the level,** so that a stricter one counts from the next call. In the signed definitions ([ADR-0036](0036-the-owner-signs-each-version-of-the-definitions.md)) it would first need a merge, a signature and a synchronisation. The price: whoever takes over a service that can write to the database can raise a level.

Setting a level needs no login of the last hour, unlike an approval, because a session ends after 12 hours anyway.

### Approved providers

| Provider | Levels | Conditions |
| --- | --- | --- |
| Hetzner | `eu`, `standard` | Processes in Germany and Finland, and stores nothing |
| Mistral | `standard`; `eu` only through `api.eu.mistral.ai`, without a fallback to another address | **May train on code sent to its preview models, and store it.** The switch against training is on, for the models where it works |
| Anthropic, direct API | `standard` | No EU region |
| OpenAI, Google | Not approved | To be checked before they are used |

Each needs a key made for tada and an accepted data processing agreement. [ADR-0048](0048-approve-openscale-for-the-level-standard-after-its-answers.md) proposes OpenScale.

**The owner accepted the training by Mistral on 2026-12-19, also for private code,** because Mistral 5 Flash gave a usable patch for all twelve tasks of the [baseline](../research/baseline.md#comparison-of-the-models) at a fraction of the price of the others. Four of them needed a correction.

### Use of outputs

tada does not train or fine-tune models with outputs of any provider. Recorded runs serve to evaluate and improve tada's own prompts and pipelines, and are not passed on as training data.

## Open points

These need an answer from a provider or a lawyer. **All are unresolved.**

| # | Question | Who can answer | Matters for |
| --- | --- | --- | --- |
| U1 | Anthropic forbids using its services "to build a competing product or service". Does a platform for coding agents count? Google Cloud has a similar clause | Anthropic sales, lawyer | Others who run tada. The owner chose a licence that allows this ([ADR-0047](0047-publish-tada-under-the-functional-source-license.md)) knowing that it is open, and accepts the risk for own use |
| U2 | Hetzner forbids "the transfer of the AI Services to third parties". Does that cover users outside the operator's organisation? | Hetzner support | Users from outside the organisation |
| U3 | Commits and items contain names and e-mail addresses. Which basis under the GDPR covers sending them to a provider, and to the USA? | Lawyer or data protection officer | The first repository with data of people other than the owner |
| U4 | Can we get zero retention from Anthropic? | Anthropic sales | A stricter level than `standard` |
| U5 | Who owns outputs from Hetzner? No clause was found | Hetzner support, lawyer | Selling software made with it |
| U6 | Claude Code in a product: end users must bring their own credentials, and no login method may be removed. Does that apply to own use? | Anthropic sales | A `claude-code` executor |
| U7 | OpenAI's approval for "intermediary platforms", its EU region, and Google's clauses on competition | OpenAI and Google sales | Approving them |
| U8 | How long and where does Mistral store requests by default, and are models that are not previews used for training? | Mistral support | A level without training |

## Consequences

- **Training cannot be undone.** Code that Mistral has used stays in its models, also if a repository becomes private later. tada's tasks can end up there too, and then no longer serve to evaluate those models.
- A repository that must be kept out of training, but needs a model, needs a new level and a change of this ADR.
- At `eu`, Hetzner and Mistral are two families of models, so an independent reviewer is possible there.
- A preview model can change or disappear without much notice. Recorded results name the date.
- Developers cannot use their own Claude subscription through tada, although that would be cheaper.

## Alternatives considered

- **Allow or forbid, without levels:** simpler, but it treats a provider in the EU that stores nothing like one in the USA that stores for 30 days.
- **A list of providers per repository:** more flexible. But every new provider needs a decision for each repository, and the list hides the reason.
- **`standard` as default:** a forgotten setting would send private code out, which cannot be undone.
- **A level `public`, or Mistral only for `standard`:** would keep private code, or `eu`, out of training. The owner decided against both on 2026-12-19.
- **Subscription logins:** Anthropic and Google restrict or forbid this in third-party software.
- **Claude through Amazon Bedrock or Google Cloud:** would bring Claude to `eu`, at the price of another provider, contract and interface. Worth it when an `eu` repository needs Claude.
- **The level in the signed definitions:** harder to forge, but slow when a repository has to be closed.

## Revisit trigger

- A provider changes its terms, storage or regions. The gateway's list of routes carries the date of the last check, which is repeated every six months.
- Mistral 5 Flash stops being a preview, or the EU endpoint does not have the model that is used.
- An open point is answered in a way that changes the decision.
- tada gets users or repositories of people other than the owner, or is sold.

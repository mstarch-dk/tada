# ADR-0004: Model providers: API keys only, and a data level per repository

- **Status:** Accepted
- **Date:** 2026-12-18
- **Deciders:** Martin Starch

## Context

tada sends source code to model providers from automated runs. Before it processes a real repository, three things must be clear: whether the terms allow this, which credentials it may use, and which code may go where. Plan v3 asks for this decision in section 13, and the threat model in T07 and T09.

[ADR-0003](0003-run-agents-with-the-openhands-agent-server.md) makes Anthropic and Hetzner the providers of phase 1. OpenAI and Google follow in phase 3. Wrapped CLIs come later.

The evidence, with quotes and dates, is in [provider-terms.md](../research/provider-terms.md). It is an engineer's reading and not legal advice.

## Decision

**tada uses only API credentials that belong to its operator, and keeps them in the model gateway. Every repository has a data level that says which providers may see its code. The default is none.**

### Credentials

1. **API keys or cloud credentials only.** Logins of consumer subscriptions (Claude Pro or Max, ChatGPT, a personal Google account) are never used in tada, also not in local development through the gateway.
2. **Only the gateway has them.** Sandboxes get run tokens.
3. **One key per provider and environment,** with a spending limit at the provider. Keys are rotated at least every 90 days. Hetzner tokens have no expiry date that we could find, so nothing does this for us.
4. **Only paid services.** Unpaid tiers can use the data for training.
5. **The gateway does not hide what it is.** It sends no false client name, and does not spread requests over keys or accounts to get around a limit.

### Data level per repository

| Level | Code may go to | For |
| --- | --- | --- |
| `none` (default) | No provider. Only the `fake` and `replay` modes work | Every new repository, until the owner decides |
| `eu` | Only routes that process in the EU and store no content. Today that is Hetzner | Private code that should stay in the EU |
| `standard` | All approved providers, up to 30 days of storage, also outside the EU. In phase 1: Anthropic and Hetzner | Public code, and private code for which the owner accepts this |

- **Who sets it:** the owner of the repository, as an administrator of tada, with name, date and reason. It is stored in tada's database, and `tada repositories level` changes it. An agent and an assistant cannot, and each change is in the audit log ([why](#where-the-level-is-stored)).
- **What must be true for `eu` or `standard`:** the secret scan is clean; no production data or customer data is in the repository; no contract forbids sending the code to a subcontractor; the data processing agreement with each provider is accepted.
- **How it is enforced:** the gateway reads the level through the run token and refuses any other route before it sends anything. This covers every agent, including reviewers, evaluations and embeddings. A fallback never leaves the level. The run manifest records the level and the route.
- **Derived data keeps the level** of its repository: issues, transcripts, memories and evaluation cases. If a run uses several repositories, the strictest level applies.
- **Changing to a stricter level** stops new requests at once. Data that a provider already has stays there until its storage period ends.

### Where the level is stored

*Changed 2026-12-25, TASK-36. The owner decided it. Before, this ADR named `platform-config`, which was never built for the level.*

**The row in the database is the source, and there is no copy elsewhere.**

- **A stricter level has to work at once.** With one command it counts from the next call. In `platform-config` it would first need a merge, a signature of the owner and a synchronisation ([ADR-0036](0036-the-owner-signs-each-version-of-the-definitions.md)).
- **The models of the roles and the permission for unattended work are stored the same way,** each with a person and an entry in the audit log.
- **What it costs:** whoever takes over a service of tada that can write to the database can raise a level. A signed file would prevent this only if `model-gateway` checked the signature itself.
- **No login of less than 1 hour ago is needed,** unlike for an approval. A session ends after 12 hours, or 1 hour without use, so it would add little.

### Approved providers

| Provider | Status | Conditions |
| --- | --- | --- |
| Hetzner | Approved for `eu` and `standard` | Agreement on data processing accepted in the account |
| Anthropic, direct API | Approved for `standard` | Not for `eu`: the direct API has no EU region |
| OpenAI, Google | Not approved yet | Checked again before phase 3 |

*Note 2026-12-19, TASK-8: [ADR-0017](0017-approve-mistral-for-public-and-private-code.md) adds Mistral, approved for `standard` and, through its EU endpoint, for `eu`. Mistral may train on code sent to its preview models and may store it, so both levels now include that.*

*Note 2026-12-26, TASK-48.1: [ADR-0048](0048-approve-openscale-for-the-level-standard-after-its-answers.md) proposes OpenScale for `standard`. It is not approved before its questions are answered.*

Claude in the EU is possible through Amazon Bedrock or Google Cloud. It is not part of phase 1. It becomes interesting when an `eu` repository needs Claude.

### Use of outputs

tada does not train or fine-tune models with outputs of any provider. Recorded runs are used to evaluate and improve tada's own prompts and pipelines, and not as training data. They are not passed on for that purpose either.

## Open points

These need an answer from a provider or a lawyer. **All are unresolved.**

| # | Question | Who can answer | Needed before |
| --- | --- | --- | --- |
| U1 | Anthropic forbids using its services "to build a competing product or service". Does a platform for coding agents count, for own use and if offered to others? Google Cloud has a similar clause | Anthropic sales, lawyer | Offering tada to anyone else. For own use, the owner accepts the risk until it is answered |
| U2 | Hetzner forbids "the transfer of the AI Services to third parties". Does that cover users outside the operator's organisation? | Hetzner support | Users from outside the organisation |
| U3 | Commits and issues contain names and e-mail addresses. Which basis under the GDPR covers sending them to a provider, and to the USA? | Lawyer or data protection officer | The first repository with data of people other than the owner |
| U4 | Can we get zero retention from Anthropic? | Anthropic sales | Not blocking. It would allow a stricter level than `standard` |
| U5 | Who owns outputs from Hetzner? No clause was found | Hetzner support, lawyer | Selling software made with it |
| U6 | Claude Code in a product: end users must bring their own credentials, and no login method may be removed. Does that apply to own use? | Anthropic sales | A `claude-code` executor |
| U7 | OpenAI's approval for "intermediary platforms", its EU region, and Google's clauses on competition | OpenAI and Google sales | Phase 3 |

*Note 2026-12-25, TASK-39: tada has a licence that lets others run it ([ADR-0047](0047-publish-tada-under-the-functional-source-license.md)). U1 was to be answered before tada is offered to anyone else, and is still open. The owner chose the licence knowing this.*

## Consequences

- **Phase 1 can start on a repository of the owner,** with Hetzner and Anthropic. Before that, the owner accepts both data processing agreements and sets the level.
- The pilot repository needs a level before it is chosen (TASK-1.27). With `eu`, only the models on Hetzner are available, and the independent reviewer of phase 2 must be a different model family there, for example GLM and Qwen.
- `model-gateway` needs a table of routes with provider, region and storage, and a check of the level. This belongs to phase 1.
- Hetzner offers no guaranteed availability. A repository at level `eu` has no other provider to fall back to, so its runs wait.
- Developers cannot use their own Claude subscription through tada, although that would be cheaper.
- Storage at tada itself is a separate subject, in TASK-3.

## Alternatives considered

- **Allow or forbid, without levels:** simpler, but it would treat Hetzner, which stores nothing and stays in the EU, like a provider in the USA that stores for 30 days.
- **A list of providers per repository:** more flexible. But every new provider would need a decision for each repository, and it hides the reason. Levels name the property that matters.
- **`standard` as default:** less work at onboarding. A forgotten setting would then send private code out, which cannot be undone.
- **Subscription logins:** Anthropic and Google restrict or forbid this in third-party software.
- **Only Hetzner:** the simplest answer for data protection. But how well its models do the work is not known yet, and the plan needs two model families.
- **Claude through Bedrock from the start:** would make `eu` stronger, at the price of another provider, contract and interface in phase 1.
- **The level in `platform-config`, signed by the owner:** harder to forge, but slow when a repository has to be closed.

## Revisit trigger

- A provider changes its terms, storage or regions. The gateway's list of routes carries the date of the last check, and it is checked every six months and before each phase.
- An open point is answered in a way that changes the decision.
- tada gets users outside the owner's organisation, or is sold.
- A repository at level `eu` needs better models than Hetzner offers.

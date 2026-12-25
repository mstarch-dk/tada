# ADR-0047: Publish tada under the Functional Source License

- **Status:** Accepted
- **Date:** 2026-12-25
- **Deciders:** Martin Starch

## Context

The repository has been public since 2026-12-19 without a licence. So all rights were reserved: people could read tada, but not run or change it. TASK-7 left the choice to the owner. Pull requests from outside are now welcome too, and need clear terms.

The code of others in the repository is under Apache-2.0 and MIT, and allows any of the licences below. The logos in the diagrams keep their own ([notices](../../THIRD_PARTY_NOTICES.md)).

## Decision

**tada is published under [FSL-1.1-ALv2](../../LICENSE.md), the Functional Source License 1.1 with Apache 2.0 as future licence. The copyright holder is Martin Starch.** Everybody may use, change and share it, except in a commercial product or service that competes with it. Two years after a version was made available, it is also under Apache-2.0.

**Contributions of others come in under Apache-2.0** ([CONTRIBUTING.md](../../CONTRIBUTING.md#licence-of-your-contribution)). Under the FSL, the ban on competing products could also bind the owner, for the code of each contributor. Apache-2.0 lets the owner publish that code under the FSL, sell tada, and change the licence later. No separate agreement has to be signed.

## Consequences

- Others may run tada for their own work, and read, change and share the code.
- **tada is source-available, and must not be called open source.** The FSL limits a use, which the [Open Source Definition](https://opensource.org/osd) does not allow. Some companies, distributions and contributors avoid such software.
- A version that was published keeps its licence. A later change counts only for later versions.
- **[U1 in ADR-0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md#open-points) is still open:** whether a platform for coding agents is a "competing product" for Anthropic. It was to be answered before tada is offered to anyone else. Whoever runs tada uses their own keys, and has to follow the terms of their providers.
- No lawyer has read this decision.
- No diagram in `docs/architecture/` changes.

## Alternatives considered

- **Apache-2.0:** the usual choice for such tools, and open source. But anybody could sell tada as a service at once.
- **AGPL-3.0:** open source, and makes a service publish its changes. It does not stop a competing service, and many companies do not allow it.
- **MIT:** as free as Apache-2.0, without its explicit patent licence.
- **Contributions under the FSL too:** simpler to explain, but could keep the owner from selling tada.
- **A contributor agreement to sign:** clearer in law, but a hurdle for small fixes, and needs a tool.

## Revisit trigger

- Somebody wants to sell tada, or a company wants to use it and cannot accept the FSL.
- U1 is answered in a way that forbids offering tada to others.
- A contribution is large enough that its terms should be signed.

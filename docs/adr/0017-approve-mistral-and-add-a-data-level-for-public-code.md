# ADR-0017: Approve Mistral and add a data level for public code

- **Status:** Proposed
- **Date:** 2026-12-19
- **Deciders:** Martin Starch

## Context

[ADR-0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) approves Anthropic and Hetzner. On 2026-12-19 Martin Starch decided that Mistral should be an approved provider too. The reason is the [baseline](../research/baseline.md#comparison-of-the-models): Mistral 5 Flash gave a usable patch for all twelve tasks it ran, for €1.01 in total. Four of them needed a correction, and three of those gave wrong results in some case. GLM 5.3 on Hetzner needed €4.91 for four of these tasks, failed two of them, and is paused.

One term stands in the way of simply adding Mistral to the list. Mistral 5 Flash is a public preview, and Mistral may train on everything sent to a preview, whatever the opt-out or the retention setting ([provider-terms.md](../research/provider-terms.md#mistral)). The level `standard` of ADR-0004 also covers private code, and its conditions say nothing about training, because neither approved provider trains on the data. With Mistral in that level, private code could end up in a model, which cannot be undone.

## Decision

**Mistral is an approved provider, for public code only. A new data level `public` says that.** ADR-0004 stays in force and is extended by this.

| Level | Code may go to | For |
| --- | --- | --- |
| `none`, `eu`, `standard` | As in ADR-0004. Never to a route that may train on the data | As in ADR-0004 |
| `public` (new) | All routes of `standard`, and routes that may train on the data. Today that is Mistral | Repositories that anyone can read on the internet |

| Provider | Status | Conditions |
| --- | --- | --- |
| Mistral | Approved for `public` | An API key made for tada, with a spending limit at Mistral |

- **What must be true for `public`:** the repository is public, and the conditions of ADR-0004 for `standard` hold, such as a clean secret scan and no personal or customer data. The owner sets the level, as for the others.
- **Derived data is the weak point.** Issues, transcripts and memories of a `public` repository also go to Mistral. Nothing that is not public may be put into them: no logs from a real system, no private notes.
- **If the repository becomes private,** its level must change first. What Mistral already has stays there.
- **A security fix is not public before its release.** It must not go to a route that may train on the data.
- **Several repositories in one run:** the strictest level applies, as in ADR-0004. `public` is the least strict.
- **market-radar gets the level `public`** instead of `standard` ([ADR-0014](0014-market-radar-is-the-pilot-repository.md)).

## Consequences

- Mistral 5 Flash can run tasks of the pilot in phase 1. Which model is the default is decided from the results of the baseline, not here.
- Repositories at `standard` and `eu` cannot use it. They keep Anthropic and Hetzner.
- `model-gateway` needs a property "may train on the data" for each route, and refuses such a route below the level `public`.
- `model-gateway` also needs a translation, which [ADR-0003](0003-run-agents-with-the-openhands-agent-server.md) did not expect: Mistral does not accept Anthropic's Messages format, and the support for Mistral in OpenHands removes earlier thinking. The baseline has a tested translation in `dev/baseline/mistral.go`.
- A preview can change or disappear without much notice. The gateway needs a second model to fall back to, and recorded results name the date.
- Our tasks can end up in Mistral's later models. They can then no longer be used to evaluate those models.
- On acceptance, in the same commit: a note in the plan, `docs/architecture/README.md` with Mistral and the new level, the level in ADR-0014, and a link in ADR-0004.

**Not known yet:** how long Mistral stores requests by default, where the default endpoint processes them, and whether paid use of models that are not previews is free of training by default. None of these blocks public code. They must be answered before any private code goes to Mistral.

## Alternatives considered

- **Approve Mistral for `standard`:** the shortest change. But private code of a repository at `standard` could then be used for training, without anyone noticing.
- **An exception for market-radar only,** as for the baseline: enough for the pilot, but every further public repository would need its own exception, and the gateway would need a list of names instead of a rule.
- **Wait until Mistral 5 Flash is no longer a preview:** the training clause would probably go away. The date is not known, and phase 1 would start with a weaker or more expensive model.

## Revisit trigger

- Mistral 5 Flash stops being a preview, or Mistral changes its terms. Then check whether it can move to `standard`.
- The remaining runs of the baseline show that it is not good enough.
- A repository at level `public` becomes private, or gets data that is not public.

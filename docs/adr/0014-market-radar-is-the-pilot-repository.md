# ADR-0014: market-radar is the pilot repository

- **Status:** Accepted
- **Date:** 2026-12-18
- **Deciders:** Martin Starch

## Context

Phase 0.5 measures what an existing agent achieves on a real repository, and phase 1 must deliver a real pull request there. Both need one repository. [Plan v3, section 3.6](../../plans/01-platform-plan-v3.md#36-pilot-and-dogfooding-policy) asks for a non-critical one with real tests and CI. [ADR-0004](0004-model-providers-api-keys-only-and-a-data-level-per-repository.md) asks for a data level, and [ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md) says which work counts.

Three repositories of the owner were measured: [pilot-candidates.md](../research/pilot-candidates.md).

## Decision

**The pilot is [market-radar](https://github.com/mstarch-dk/market-radar), a public Python application with a React interface. Its data level is `standard`.**

- **Data level:** set by Martin Starch on 2026-12-18. Reason: the code is already public.
- **Work in scope:** bug fixes first, as phase 1 supports nothing else, and mainly in the Python part. Changes judged by eye in `web/` are refused (R4), and so are changes to `.github/` (R6).

**These must be true before the first run:**

| # | Condition | State on 2026-12-18 |
| --- | --- | --- |
| 1 | The tests pass on today's date | Met: [pull request 58](https://github.com/mstarch-dk/market-radar/pull/58) is merged. Before it, they failed on most days |
| 2 | Tests that fail in 2027 are fixed, or recorded as known failures | Met: [pull request 59](https://github.com/mstarch-dk/market-radar/pull/59) is merged. The owner decided to assume the tax rules of 2026 for 2027. 2028 will need the same |
| 3 | The other conditions of ADR-0004: agreements on data processing with each provider used, and no production or customer data in the repository | Met: the secret scan is clean, and Martin Starch confirmed the rest on 2026-12-18 |
| 4 | Tests run under gVisor | Not tested |
| 5 | GitHub requires an approval for `main` | Not yet: a pull request and five checks are required, but no approval. *Note 2026-12-21, TASK-12.16: met. The owner can still complete a pull request without it* |
| 6 | `AGENTS.md` is in the repository | [Draft](../research/market-radar-AGENTS.md) |

Conditions 4 and 5 are needed for phase 1 only. The [minimum controls](../threat-model.md#before-the-first-run-on-a-real-repository) apply as well.

## Consequences

- **Phase 0.5 can start** when conditions 1 to 3 and 6 are met, the baseline has its own safety rules (criteria 1 to 6 of TASK-6, from open item O11 of the threat model), and the owner provides an API key with a spending limit.
- **An evaluation set is within reach.** 34 past changes were replayed: their tests fail before the change and pass after it. 18 can be used almost as they are. The others test names that only the solution introduced, so their checks must be rewritten.
- **The clock must be part of a run.** Old versions only pass on their own date. The environment needs a fixed date for evaluation tasks, and the run manifest must record it.
- **The sandbox needs** Python 3.14 with uv, Node 22 with pnpm, an init process, and packages from PyPI and npm (TASK-2). It needs no service sidecars, so the pilot does not test those.
- **Slow tests cost agent time.** The full suite takes over 7 minutes on one core, and 2 to 3 minutes with four workers.
- **There are no issues on GitHub.** The open work is in a Backlog.md board that is not in the repository. The owner must provide it.
- **The result says little about other kinds of repositories.** The code was written largely with Claude, is about two months old, and has one maintainer and good tests. That is easier than most.
- Threat model O8 is answered: CI has no secrets. The release workflow can write to the repository, but starts only on a version tag.

## Alternatives considered

- **Sharpquill** (C# and Vue): a good second pilot, with faster tests and stricter CI. It needs Postgres, and much of its work is migrations, login or appearance, which ADR-0006 refuses.
- **games-park** (JavaScript): no tests and no CI, and games are judged by eye.
- **tada itself:** only after protected paths are enforced (plan, section 3.6).

## Revisit trigger

- market-radar does not run under gVisor, or the trial run of ADR-0003 fails because of the repository.
- Fewer than 20 evaluation tasks remain after their checks are rewritten.
- Less than five supported tasks per month arrive. Then add Sharpquill.
- The repository becomes private, or gets personal data. Then set the data level again.

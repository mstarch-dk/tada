# ADR-0050: Planning asks models without a run, and has an account of its own

- **Status:** Proposed
- **Date:** 2026-12-28
- **Deciders:** Martin Starch

## Context

A model can help before there is work: to write the criteria of an item, or to plan several items that overlap. Such questions come again and again, some before the item is stored, and they cost money that belongs to no run. The service that people reach, `api`, has no way to a model, on purpose.

## Decision

**`orchestrator-worker` asks `model-gateway` directly, over a connection that is always there, and what planning costs is kept apart from the runs.**

1. **No run, step or sandbox** is made for a question. `api` writes it into Postgres, and the worker takes it. `api` gets no key and no new connection.
2. **The token names planning work** instead of a run and a step. Only `model-gateway` accepts it: no git, no tools, no packages.
3. **Planning has an account of its own, over all items.** Each piece of work notes its kind and, once known, its item. So the owner sees what planning costs in total, and what it cost for one item, without mixing it with the cost of runs.
4. **The account can have a limit.** It lies within the limit for everything, so planning never uses more than its part. How high it is, each installation decides.
5. **Only questions without tools go this way.** Who reads a repository or runs something needs a sandbox, and so a run.

How it works is in [internal/planning](../../internal/planning/README.md).

## Consequences

- A person gets an answer within seconds, and the page of an item shows what planning it cost.
- A central planner that is responsible for several items can use the same account and connection. It does not exist yet.
- The worker, which holds the key for tokens, reads the answer of a model itself. It takes only fixed fields of limited size from it, and runs nothing.
- Who takes over the worker can ask models without a run. The limits are the barrier, as for the runs that it can start.

## Alternatives considered

- **A run for each question,** as for the reasons of failed runs: a sandbox starts for each one, and its cost is among that of the runs.
- **`api` asks `model-gateway`:** one step less, but the service that the browser reaches would hold a key that spends money.
- **A service of its own for planning:** the cleanest separation, and one more thing to run before anybody knows how much planning there will be.
- **Only a limit for each question:** nobody would see what planning costs in total or for an item.

## Revisit trigger

The first planner that works without a click; planning that needs tools or the repository; or planning that becomes a large part of the whole cost.

# ADR-0007: Go control plane with a React and TypeScript UI

- **Status:** Accepted
- **Date:** 2026-12-18 (recorded; decided on 2026-12-17)
- **Deciders:** Martin Starch

## Context

The control plane is the set of tada's own services: API, orchestrator worker, gateways and integrations. It talks to Temporal, Kubernetes, git hosts and model providers, and runs for years. The repository was empty, so the choice was free. The owner asked for a language with strong static types.

Plan v3: [Decisions](../../plans/01-platform-plan-v3.md#context) and [section 1, Architecture](../../plans/01-platform-plan-v3.md#1-architecture). This ADR records a decision from the planning session on 2026-12-17.

## Decision

**All services of the control plane are written in Go, in one repository with one module and one binary per directory in `cmd/`. The web interface is written in React and TypeScript.**

- Both sides use the same API definition in `proto/`. Go code is generated from it with buf; the client for the web interface will be generated in the same way.
- Other languages are used only where they are needed inside a sandbox, for example by the OpenHands agent server, which is Python. They talk to the control plane through an API.

## Consequences

- Go has the official client libraries for Kubernetes, and Temporal itself is written in it. Both matter for sandboxes and workflows.
- Services are single static binaries, so images are small and start fast.
- Go's type system is less expressive than that of the alternatives. It has no sum types, so the compiler does not notice a forgotten case in a state machine. Tests and linters have to.
- Two languages must be maintained. The generated client keeps the types of the API the same on both sides.
- Tools for working with language models appear in Python first. tada depends on this less, because it wraps existing agents ([ADR-0011](0011-wrap-existing-agents-and-defer-an-own-agent-loop.md)).

## Alternatives considered

The options and their properties as they were presented to the owner:

- **Python,** the first recommendation: the best libraries for language models. Not chosen, because the owner asked for strongly typed languages instead.
- **Kotlin on the JVM:** a richer type system, with sealed classes and null safety, and a mature Temporal SDK. Heavier at runtime and larger images.
- **C# and .NET:** strong types and a good Temporal SDK. Fewer libraries and tools around Kubernetes.
- **TypeScript for everything:** one language and shared types with the web interface. But types are gone at runtime, so data must be validated separately.
- **Go with Python workers:** more moving parts than one language.
- **Rust:** left out, because its Temporal SDK was not considered stable at the time.

For the web interface, no alternative to React was compared.

## Revisit trigger

- A part that tada needs has no usable Go library, and an API to another language would cost more than rewriting the service that needs it.
- The web interface is started (phase 2) and generating its client from `proto/` does not work well.
- tada decides to write its own agent loop. Then look again at the language for that part only.

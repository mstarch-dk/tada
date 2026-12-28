# ADR-0007: Go control plane with a React and TypeScript UI

- **Status:** Accepted
- **Date:** 2026-12-17
- **Changed:** 2026-12-28, TASK-34.2
- **Deciders:** Martin Starch

## Context

The control plane is the set of tada's own services: API, orchestrator worker, gateways and integrations. It talks to Temporal, Kubernetes, git hosts and model providers, and runs for years. The repository was empty, so the choice was free. The owner asked for a language with strong static types.

## Decision

**All services of the control plane are written in Go, in one repository with one module and one binary per directory in `cmd/`. The web interface is written in React and TypeScript.**

- Both sides use the same API definition in `proto/`. The Go code and the client for the web interface are generated from it with buf.
- Other languages are used only where they are needed inside a sandbox, for example by the OpenHands agent server, which is Python. They talk to the control plane through an API.

## Consequences

- Temporal itself is written in Go, which matters for the workflows. For Kubernetes, tada calls the API without the official library, to keep the dependencies few ([T16](../threat-model.md)).
- Services are single static binaries, so images are small and start fast.
- Go's type system is less expressive than that of the alternatives. It has no sum types, so the compiler does not notice a forgotten case in a state machine. Tests and linters have to.
- Two languages must be maintained. The generated client keeps the types of the API the same on both sides.
- Tools for working with language models appear in Python first. tada depends on this less, because it wraps existing agents ([ADR-0003](0003-run-agents-with-the-openhands-agent-server.md)).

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
- tada decides to write its own agent loop. Then look again at the language for that part only.

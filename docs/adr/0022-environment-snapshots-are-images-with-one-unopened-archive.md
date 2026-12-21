# ADR-0022: Environment snapshots are images with one unopened archive

- **Status:** Proposed
- **Date:** 2026-12-20
- **Deciders:** Martin Starch, by merging it

## Context

A run needs the dependencies of a repository at once, and must not be able to change them for the next run (threat [T23](../threat-model.md#t23-cache-and-snapshot-poisoning)). [Plan v3, section 7](../../plans/01-platform-plan-v3.md#7-execution-environments-and-sandboxing) asks for snapshots and read-only caches, but not how they are made.

Two things narrow the choice. Sandboxes have a read-only root, and writable directories that start empty and are kept in memory. And installing runs code of others, so the result is hostile data until the opposite is shown (T19).

## Decision

**A snapshot is a Docker image: a toolchain, plus one tar with the installed dependencies that tada never unpacks itself. Each run unpacks its own copy inside its sandbox.**

1. **Specifications are in tada,** in `definitions/environments`, and are built into the binary. They are a protected path.
2. **The job `env-builder` installs inside a sandbox,** through `sandbox.Provider`, with the package mirror as the only way out and no credentials. It clones only the default branch of the product.
3. **The ID of the image is the hash in the manifest.** It covers the toolchain, the dependencies, the commit, the agent and the specification, which is in a label. Asking for an image by its ID cannot give another one.
4. **Agent and gates use the same snapshot,** in different sandboxes. The agent is one directory, `/opt/tada`, that `env-builder` copies into the snapshot on request.
5. **Snapshots stay on the sandbox server,** in its Docker. There is no table and no registry yet.

## Consequences

- **Read-only follows from the sandbox.** No mount or change to the interface of `sandbox` was needed.
- **Package managers behave as usual:** a run may change its copy, so `go get` and `uv add` work for a run that may pull.
- **It costs memory and a few seconds per run,** because the copy is in memory. The numbers are in the [reports](../readiness/). Plan the sandbox server for it.
- **A snapshot takes as much disk as its dependencies,** and nothing removes old ones yet. A run that is repeated later needs its snapshot, or an equal one made from the same commit.
- **The gates may get an image with the agent in it.** It does not run there. A new version of the agent needs new snapshots.
- Object storage holds no snapshots, unlike the plan and ADR-0009 expected. Changed: [services.md](../architecture/services.md), [agent-run.md](../architecture/agent-run.md) and [deployment.md](../architecture/deployment.md).

## Alternatives considered

- **`docker build` with the install commands:** simplest, and what the baseline does. But a build runs outside our sandbox, with the internet and the normal runtime.
- **`docker commit` of the sandbox:** does not include directories in memory, which is where everything is installed.
- **Unpacked files in the image, linked into the checkout:** no copy per run, but `.venv` and `node_modules` would be read-only, and package managers fail or behave in another way.
- **A volume or a mount of the host, read-only:** saves memory. But the provider has no mounts, by design, and Kubernetes would need another solution.
- **An archive in object storage:** each run would download it, and the worker would have to check its hash. Better when there is more than one sandbox server.

## Revisit trigger

- A second sandbox server, or Kubernetes: then snapshots need a registry. *Note 2026-12-20, TASK-12.6 [Sandbox provider for Kubernetes]: a worker in a cluster [reads them from one](../../internal/environment/README.md#where-snapshots-are). The pilot does not change.* *Note 2026-12-21, TASK-16 [Publish environment snapshots]: a job in the cluster builds and publishes them there, without Docker ([ADR-0028](0028-a-job-in-the-cluster-publishes-snapshots-and-alone-may-write-them.md)).*
- Unpacking takes more than 30 seconds, or memory limits the number of runs.
- The disk of the sandbox server fills up.

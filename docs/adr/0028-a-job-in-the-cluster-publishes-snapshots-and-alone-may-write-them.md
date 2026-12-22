# ADR-0028: A job in the cluster publishes snapshots, and alone may write them

- **Status:** Proposed
- **Date:** 2026-12-21
- **Deciders:** Martin Starch, by merging it

## Context

In a cluster, `orchestrator-worker` finds the snapshot of a repository by its tag in an image registry (TASK-12.6 [Sandbox provider for Kubernetes]). Until now only `make kind-snapshots` filled it, by hand, with `env-builder` and the Docker of the developer's machine. On a real cluster nothing would, so every run would end with a message for a person.

[ADR-0022](0022-environment-snapshots-are-images-with-one-unopened-archive.md) makes a snapshot with Docker: `docker build` puts the file of dependencies into an image. A cluster has no Docker to give a job, and one that could build images there could also start privileged containers. And a snapshot is built from code of others and used by every later run, so whoever may write to the registry can poison all runs of a repository (threat [T23](../threat-model.md#t23-cache-and-snapshot-poisoning)).

## Decision

**A CronJob runs `env-builder publish` in the cluster. It installs in a sandbox of a namespace of its own, puts the image together itself, without Docker, and pushes it with the login that only it has. The worker and the nodes only read.**

1. **The install runs in a pod sandbox** of the provider for Kubernetes, in a second release of `tada-sandboxes` that opens only `package-mirror`. The worker's namespace stays the worker's: it removes the sandboxes there that it does not know.
2. **The image is the toolchain, the agent and one more layer.** `Publisher` copies the layers of the toolchain and of the stage `layer` of the agent image from the registry of tada's images, adds an uncompressed layer with only `/dependencies.tar`, and writes the configuration and an OCI manifest. The result equals what ADR-0022 builds with Docker. Deploying tada pushes the toolchains under the tag that the Dockerfile's hash gives.
3. **The tag with the name moves last.** Each snapshot first gets a tag of its own, with the time and the commit. A build that fails or is stopped leaves the snapshot before in use.
4. **It builds only what changed:** the tip of the default branch, the specification, the toolchain or the agent. Each snapshot names its toolchain and agent with their digests for that.
5. **The registry refuses every write without the login of the job.** It is in one Secret, which only the pod of the job mounts; no sandbox sees it. In kind a front with nginx asks for it; a real registry has robot accounts for this.
6. **Withdrawing deletes a snapshot,** with `env-builder withdraw`; the newest of the others then takes its place. Nothing deletes old snapshots by itself yet.

## Consequences

- **A run in a cluster needs no person** for its snapshot, once the repository is in the list of the job. The first build takes some minutes, the others only when something changed.
- **The job has two credentials:** the login of the registry, and in kind a token that reads the fixtures of the stand-in. It has no secret of a product, and neither reaches a sandbox.
- **Old snapshots stay,** because a repeat of a run needs its own. The registry grows by one snapshot for each change of a default branch. A rule for keeping and deleting them is still to be decided, with the first real registry.
- **Staging and prod have no registry yet.** Their values files say so; the addresses there are placeholders.
- Registry login for reading is TASK-17 [Log in to the registry of snapshots]. `Registry` already sends a login if it has one. *Note 2026-12-22: built. The worker and the nodes have [a login that may only read](../environments.md#the-login-for-reading-snapshots), and the registry refuses everybody without one.*
- Changed: [services.md](../architecture/services.md), [deployment.md](../architecture/deployment.md) and the poster [package.svg](../architecture/package.svg).

## Alternatives considered

- **Docker in the cluster, or a builder such as BuildKit or Kaniko:** needs privileges or a daemon next to code of others, and a new image to keep up to date. The image here is simple enough to write without one.
- **A build server outside the cluster with Docker, as on the pilot:** another machine, and the cluster would depend on it for each new commit.
- **The registry of tada's images for snapshots too:** in kind everybody may write to it, and one login for both would let the job change tada's own images.
- **A tag for each commit instead of the moving tag:** the worker would have to list tags and pick the newest; moving one tag keeps `Registry` as it is.

## Revisit trigger

- The first real registry for staging or prod is chosen: then decide how long old snapshots stay.
- A repository has dependencies that take longer than the timeout of the job, or the registry fills up.
- A private repository needs a credential for its clone.

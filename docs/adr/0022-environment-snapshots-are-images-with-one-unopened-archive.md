# ADR-0022: Environment snapshots are images with one unopened archive

- **Status:** Accepted
- **Date:** 2026-12-20
- **Changed:** 2026-12-30, TASK-63.4; 2026-12-28, TASK-34.2: with ADR-0028
- **Deciders:** Martin Starch

## Context

A run needs the dependencies of a repository at once, and must not be able to change them for the next run ([T23](../threat-model.md#t23-cache-and-snapshot-poisoning)). Installing them runs code of others, so the result is hostile data until the opposite is shown (T19). And whoever may write snapshots can poison all later runs of a repository.

Sandboxes have a read-only root, and writable directories that start empty and are kept in memory.

## Decision

**A snapshot is an image: the toolchains, plus one tar with the installed dependencies that tada never unpacks itself. Each run unpacks its own copy inside its sandbox. In a cluster, only the job that builds snapshots may write them.**

1. **What a repository needs is a specification in tada,** in `definitions/environments`. It names one or more toolchains with their versions, and the system libraries that only this repository needs. It is a protected path.
2. **The job `env-builder` installs inside a sandbox,** with the package mirror as the only way out and no credentials. It clones only the default branch of the product.
3. **The hash of the image is in the manifest of a run.** It covers the toolchains, the system libraries, the dependencies, the commit, the agent and the specification.
4. **Agent and gates use the same snapshot,** in different sandboxes.

| | On a server with Docker, as the pilot | In a cluster |
| --- | --- | --- |
| **Built by** | `env-builder build`, started by a person | A CronJob, `env-builder publish`, when the default branch, the specification, the toolchain or the agent changed |
| **How the image is made** | `docker build` puts the tar into it | The job puts the layers together itself, because a cluster has no Docker to give it |
| **Where it is** | In the Docker of the sandbox server, which has no internet | In an image registry of its own |
| **Who may write** | The server administrator, who builds them on their own machine and ships them. The worker can only read | Only the job, with a login that no other pod has. The worker and the nodes have one that only reads |

In the registry, each snapshot gets a tag of its own, and the tag with the name of the repository moves last. So a build that fails leaves the snapshot before in use. The job installs in a namespace of its own, because the worker removes sandboxes in its namespace that it does not know.

### The toolchains

1. **One image for each combination, put together from parts.** tada has a reviewed file for each version of a part, such as Go or Node. `env-builder` makes one Dockerfile from a common Debian base, the parts and the system libraries.
2. **Only reviewed versions are possible.** An environment names a version such as Node 26. The file of the part has the exact one, by the digest of its publisher's image. What has no such image is downloaded with an exact version, and the tool that downloads it checks the hash.
3. **System libraries are packages of Debian, by name.** Their versions are those of Debian's archive on the day of the base image, which is pinned by digest. So the same file gives the same versions.
4. **They are installed when the image is built, and never in a run.** A run is not root and does not reach Debian.

[internal/environment](../../internal/environment/README.md) has the details.

## Consequences

- **Package managers behave as usual.** A run may change its copy, so `go get` and `uv add` work.
- **It costs memory and a few seconds per run,** because the copy is in memory. The numbers are in the [reports](../readiness/).
- **Old snapshots stay,** because a repeat of a run needs its own. Nothing deletes them yet. That is to be decided with the first real registry.
- **The gates may get an image with the agent in it.** It does not run there. A new version of the agent needs new snapshots.
- **A repository with a new combination needs no new Dockerfile,** only a new version of a part does.
- **Fixes of Debian come only with a newer base image.** `make updates` proposes it.
- **Building a toolchain needs the archive of Debian,** `snapshot.debian.org`. Runs do not.
- **An agent cannot add a system library.** A change that needs one waits for a change of the environment in tada.
- **An environment has one version of each toolchain.**
- **Staging and prod have no registry yet.** Their values files have placeholders.

## Alternatives considered

- **`docker build` with the install commands:** the simplest. But a build runs outside our sandbox, with the internet and the normal runtime.
- **Unpacked files in the image, linked into the checkout:** no copy per run, but `.venv` and `node_modules` would be read-only, and package managers fail or behave in another way.
- **A volume or a mount of the host, read-only:** saves memory. But the provider has no mounts, by design.
- **An archive in object storage:** each run would download it, and the worker would have to check its hash.
- **Docker in the cluster, or a builder such as BuildKit or Kaniko:** needs privileges or a daemon next to code of others. The image is simple enough to write without one.
- **A fixed Dockerfile for each combination:** simple, but there is one for each pair of versions, and no place for a library that one repository needs.
- **Any version that an environment names:** nobody would have reviewed it, and there is no digest to check.
- **Nix, or a tool such as mise:** many versions at once, but one more system to trust and to learn.
- **A version for each system library:** Debian removes old versions from its normal servers, and each library needs others that would need a version too.
- **The registry of tada's images for snapshots too:** one login for both would let the job change tada's own images.

## Revisit trigger

- The first real registry for staging or prod is chosen: then decide how long old snapshots stay.
- Unpacking takes more than 30 seconds, or memory limits the number of runs.
- The disk of the sandbox server or the registry fills up.
- A private repository needs a credential for its clone.

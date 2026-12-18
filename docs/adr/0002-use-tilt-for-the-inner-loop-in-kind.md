# ADR-0002: Use Tilt for the inner loop in kind

- **Status:** Accepted
- **Date:** 2026-12-18
- **Deciders:** Martin Starch

## Context

Some behaviour exists only on Kubernetes, so services are also developed in the local kind cluster. Plan v3 names Tilt for this but lists Tilt, Skaffold or plain Make as an open question. The time from saving a file to the new code answering is paid on every edit, so it was measured (TASK-1.11).

Requirements: an edit to a Go service runs in kind in under 15 seconds, it works in WSL2, and the version can be pinned like the other tools.

## Decision

Use Tilt for the inner loop in kind. `make kind-dev` starts it, and Make stays the entry point for everything else. For each service, the `Tiltfile` compiles the binary on the host, copies it into the running pod and restarts it there. The version is pinned with checksums in `tools.mk`.

In the compose stack, services use [air](https://github.com/air-verse/air) instead, which compiles in the container from the mounted source.

## Measurements

Reference machine (WSL2, 16 CPUs, 16.7 GB), 2026-12-18, in the kind cluster with the compose core profile running. The service is `dev/sample`, about 25 lines and only the standard library. A script changed a string in the source and requested the page every 50 ms until it showed the new text. Values are the median of 7 runs.

| Tool and method | Edit to running | Range |
| --- | --- | --- |
| Make: compile on the host, build image, push, roll out | 4.4 s | 3.2 to 4.8 s |
| Make: own script that copies the binary into the pod | 0.9 s | 0.9 s |
| Skaffold 2.26.0: multi-stage Dockerfile | 5.5 s | 5.3 to 6.5 s |
| Skaffold: ko builder | 5.4 s | 4.2 to 5.4 s |
| Skaffold: copies the source, air compiles in the pod | 1.7 s | 1.7 to 1.9 s |
| **Tilt 0.38.0: copies the binary** | **1.2 s** | 1.2 s |
| Compose with air, for comparison | 0.7 s | 0.6 to 0.7 s |

With 40 MB of random data embedded in the binary, to stand in for a real service, Tilt took 2.0 s (5 runs, highest 3.0 s) and the image build with Make 7.0 s. The configuration in this repo gave 1.2 s, the same as the experiment.

| | Make | Skaffold | Tilt |
| --- | --- | --- | --- |
| Reacts to a saved file | no, run it by hand or add a watcher | yes | yes |
| Memory of the tool | none between runs | 105 to 145 MB | 155 to 180 MB |
| CPU of the tool in 30 s without edits | none | under 1 s | under 1 s |
| Image of the sample service | 17 MB | 17 MB; 401 MB with air, because the pod needs the Go toolchain | 17 MB |
| Binary to install | none | 132 MB | 140 MB |
| Install with `go install` | not needed | no, its go.mod has replace directives | no, same reason |
| Setup for one service | a script of about 10 lines, without a watcher, logs or port forwarding | a 15-line file, plus the air image and its configuration for the fast method | a Tiltfile of about 30 lines that further services reuse, plus a small image |
| After the pod is deleted | the copying script leaves the old code of the image | **the old code of the image runs, without a warning** | the current code runs |
| After a compile error or a crash | the next run repairs it | the next edit repairs it | the next edit repairs it |

WSL2 made no difference between the tools. All of them noticed edits on the Linux file system. A checkout under `/mnt/c` was not tried.

## Consequences

- An edit is visible in kind after about 1 to 2 seconds, against a target of 15.
- Tilt shows the logs and state of all services in one place, at <http://localhost:10350>, and forwards their ports.
- The pod in the loop is not the production image. It has a shell and a helper that restarts the binary, and a crashed service waits for the next edit instead of being restarted by Kubernetes. Tests of the packaging must use the real images and charts.
- Tilt depends mostly on one maintainer, who wrote most of the non-automated commits of the past year. If it stops, the loss is limited to the `Tiltfile` and one development image; the fallback is the copying script with Make.
- The Tiltfile is written in Starlark, one more language in the repo.
- There are two ways to reload, air in compose and Tilt in kind. Both have one shared configuration in `dev/live/`.
- TASK-1.12 decides how the Helm charts are laid out. Tilt can render charts, so the `Tiltfile` can use them when the services have them.

## Alternatives considered

- **Skaffold:** Google archives its repository on 29 January 2027 ([announcement](https://skaffold.dev/docs/)); existing releases stay available. That alone rules it out for new use. The measurements point the same way: its normal loop builds an image for every edit and takes more than four times as long. Copying files is nearly as fast as Tilt, but after a pod restart the old code runs without a warning until the next edit. Its strength, one pipeline from development to deployment, is not needed because Argo CD deploys.
- **Plain Make:** the copying script is the fastest of all in kind. It is fast because it does nothing else: watching files, logs, port forwarding, several services and the state after a pod restart would all be ours to write and maintain.

## Revisit trigger

Reopen this when an edit to a real service regularly takes more than 5 seconds in kind, when Tilt is archived or has had no release for 6 months, or when the `Tiltfile` needs more upkeep than the charts it deploys.

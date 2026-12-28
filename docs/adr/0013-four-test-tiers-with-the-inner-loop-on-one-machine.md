# ADR-0013: Four test tiers with the inner loop on one machine

- **Status:** Accepted
- **Date:** 2026-12-17
- **Changed:** 2026-12-28, TASK-34.2: with ADR-0002
- **Not built:** T3. The pilot shows part of what it would
- **Deciders:** Martin Starch

## Context

A platform for agents is slow and expensive to test if each test needs a cluster, cloud accounts and paid model calls. The owner set the goal that the inner loop can be tested on the local machine.

## Decision

**There are four tiers. Every feature must work at T1, on one machine, without a cloud account and without paid model calls. The higher tiers only prove what the lower ones cannot.**

| Tier | Runs on | For | Required for |
| --- | --- | --- | --- |
| T0 | `go test` | Logic, gates, validation, replay of workflows | Every change |
| T1 | Docker Compose | The whole stack, most integration and end-to-end tests | Every feature |
| T2 | kind with Cilium | Pods, network policies, Helm charts | A change that is about Kubernetes or a security boundary, and the end of an epic |
| T3 | Hetzner staging | gVisor, real storage and load balancers, real models with a budget | Releases |

1. **Expensive parts are replaced locally.** The model gateway replays or scripts answers, `fake-agent` applies prepared edits, and a second Forgejo stands in for GitHub.
2. **Differences between environments are configuration,** not branches in the code. Interfaces such as `SandboxProvider` have at least two implementations.
3. **What a tier does not prove is written down** in [dev-parity.md](../dev-parity.md).
4. **Compose is the main stack, and kind stays beside it.** The pilot runs on compose ([ADR-0024](0024-run-the-platform-server-with-docker-compose.md)). Kubernetes is the final target, but need not work all the time.
5. **For each change, CI on GitHub tests only with the secret scan and T0,** to save minutes, until the owner decides otherwise. The higher tiers run on the developer's machine. T1 can be started on GitHub by hand.
6. **In kind, Tilt brings an edit into the running pod** (`make kind-dev`). In compose, [air](https://github.com/air-verse/air) does it. An edit takes about a second in both ([measurements](../research/kind-inner-loop.md)).

## Consequences

- Development is cheap and needs no cloud. Tests give the same result every time.
- **A green local run can mislead.** Recorded answers keep passing after the real model has changed, and runc allows things that gVisor does not. Runs with real models and the proof on the pilot stay necessary.
- **Compose and Helm describe the same services twice** and can drift apart. A fault in kind can stay unnoticed until the end of an epic.
- **The pod in the loop with Tilt is not the production image.** Tests of the packaging must use the real images and charts.
- Tilt depends mostly on one maintainer. If it stops, the loss is limited to the `Tiltfile` and one development image.
- The machine needs about 8 GB of memory for Docker, or 12 GB with telemetry.

## Alternatives considered

- **Only Docker Compose:** the simplest, but cannot test network policies, charts or pods.
- **Only a local Kubernetes cluster:** one description of the services instead of two. The owner looked at it on 2026-12-28 and kept both: the daily tests would use the sandboxes of Kubernetes, which nothing deployed uses. It is also slower for daily work.
- **A shared development cluster on Hetzner:** closest to production, but costs money, and developers get in each other's way.
- **Skaffold instead of Tilt:** its repository is archived in January 2027, and its normal loop takes more than four times as long.
- **A script with Make instead of Tilt:** the fastest. But watching files, logs, port forwarding and the state after a pod restart would be ours to write.

## Revisit trigger

- Compose and kind give different results more than once for a reason that is not Kubernetes itself.
- `make dev-up` takes more than 2 minutes with warm images, or the stack no longer fits the memory of a developer's machine.
- A fault reaches the pilot that T1 or T2 was supposed to find.
- tada no longer needs to run outside Kubernetes. Then consider dropping T1.
- Tilt is archived or has had no release for 6 months.

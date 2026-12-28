# ADR-0013: Four test tiers with the inner loop on one machine

- **Status:** Accepted
- **Date:** 2026-12-18 (recorded; decided on 2026-12-17)
- **Deciders:** Martin Starch

## Context

A platform for agents is slow and expensive to test if each test needs a cluster, cloud accounts and paid model calls. On 2026-12-17 the owner set the goal that the inner loop can be tested on the local machine, with Docker Compose and perhaps kind.

Plan v3: [section 15, Local development and inner loop](../../plans/01-platform-plan-v3.md#15-local-development-and-inner-loop).

## Decision

**There are four tiers. Every feature must work at T1, on one machine, without a cloud account and without paid model calls. The higher tiers only prove what the lower ones cannot.**

| Tier | Runs on | For | Required for |
| --- | --- | --- | --- |
| T0 | `go test` | Logic, gates, validation, replay of workflows | Every change |
| T1 | Docker Compose | The whole stack, most integration and end-to-end tests | Every feature |
| T2 | kind with Cilium | Pods, network policies, Helm charts | Features that touch Kubernetes |
| T3 | Hetzner staging | gVisor, real storage and load balancers, real models with a budget | Releases |

- **Expensive parts are replaced locally.** The model gateway replays or scripts answers, `fake-agent` applies prepared edits, and a second Forgejo stands in for GitHub.
- **Differences between environments are configuration,** not branches in the code. Interfaces such as `SandboxProvider` and `GitProvider` have at least two implementations.
- **What a tier does not prove is written down** in [dev-parity.md](../dev-parity.md).

Tilt is the tool for the loop in kind ([ADR-0002](0002-use-tilt-for-the-inner-loop-in-kind.md)).

## Consequences

- Development is cheap and needs no cloud. Tests give the same result every time.
- **A green local run can mislead.** Recorded answers keep passing after the real model has changed, and runc allows things that gVisor does not. T3 and regular runs with real models stay necessary.
- T3 does not exist yet. Until it does, nothing is proven about gVisor, Hetzner or GitHub's limits.
- Compose and Helm describe the same services twice and can drift apart. Running the end-to-end test on both finds this.
- The plan wants T0, T1 and T2 in CI. To save minutes on the free GitHub plan, CI runs only the secret scan and T0 since 2026-12-18. T1 and T2 run locally, or on GitHub when started by hand. *(Note 2026-12-19, TASK-7: tada is public now, so minutes are no longer the reason. CI stays as it is until the owner decides otherwise.)*
- The machine needs about 8 GB of memory for Docker, or 12 GB with telemetry.

*Note 2026-12-28, TASK-55: the owner looked at one stack for everything, on kind, and kept both. The pilot runs on compose ([ADR-0024](0024-run-the-platform-server-with-docker-compose.md)), so with kind alone the daily tests would use the sandboxes of Kubernetes, which nothing deployed uses. Kubernetes stays the final target, but need not work all the time: `make kind-e2e` is required only for a change that is about Kubernetes or a security boundary, and otherwise runs at the end of an epic. On GitHub it is off.*

## Alternatives considered

- **Only Docker Compose:** the simplest, but cannot test network policies, charts or pods.
- **k3d instead of kind** (plan v1): replaced by kind in plan v2. The plans give no reason, so none is recorded here.

Not discussed during planning, and added here for completeness:

- **Only a local Kubernetes cluster:** one description of the services instead of two. Slower to start and to update, and heavier for daily work.
- **A shared development cluster on Hetzner:** closest to production, but costs money, needs a network, and developers get in each other's way. It conflicts with the owner's goal.

## Revisit trigger

- Compose and kind give different results more than once for a reason that is not Kubernetes itself.
- `make dev-up` takes more than 2 minutes with warm images, or the stack no longer fits the memory of a developer's machine.
- A fault reaches T3 that T1 or T2 was supposed to find.
- tada no longer needs to run outside Kubernetes. Then consider dropping T1.

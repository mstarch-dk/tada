# ADR-0020: Pin images by digest, and sign them when a cluster can check it

- **Status:** Proposed
- **Date:** 2026-12-20
- **Deciders:** Martin Starch

## Context

[T16](../threat-model.md#t16-malicious-dependencies-of-tada) lists signed images that the cluster checks among the missing mitigations. From phase 1 on, tada's services run next to provider keys and an administrator token for Forgejo. TASK-12.19 asks whether the pilot needs signatures, or whether they wait for Kubernetes.

- The pilot is two servers with Docker ([ADR-0005](0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md)). How its platform server runs tada's services is still open (TASK-12.15).
- One person builds, deploys and operates tada. No image is published.
- Every image is pinned by digest since TASK-12.19, and the chart of tada refuses an image without one. A digest is the hash of the contents: a registry cannot deliver anything else for it.

What each control stops:

| Attack | Digest | Signature |
| --- | --- | --- |
| A tag is moved to other contents, or the registry is taken over after we pinned | Yes | Yes |
| Somebody with access to the server starts another image | No | Only if something on the server refuses unsigned images, and that person cannot switch it off |
| The release was already bad when we pinned it | No | No, if the attacker used the project's own release process; yes, if only the registry was taken over |
| The machine that builds tada's image is taken over | No | No: the key is there too |

## Decision

**The pilot runs without signed images. Digests are required everywhere. Signatures come with the first Kubernetes cluster that runs tada outside a developer's machine, together with the admission policy that refuses an unsigned image.**

Until then:

1. **Digests are enforced,** by `make test` for what is in the repository and by the chart for tada's own image. If the pilot does not use the chart, TASK-12.15 must refuse an image without a digest in its own way.
2. **New releases wait 7 days** before they are proposed, so that a compromised one is likely to be noticed by others first.
3. **The scan and the SBOMs** show what is inside; see [supply-chain.md](../supply-chain.md).

## Consequences

- No signing key to store, rotate and lose, and no check that only looks like one: Docker itself does not verify signatures when it starts a container.
- The test "the cluster refuses an unsigned image" of T16 stays open until there is a cluster.
- A bad release that nobody notices within 7 days still gets in. Signatures would not change that.
- No diagram changes.

## Alternatives considered

- **Sign tada's image now with cosign and check it in the deploy script:** the same person, on the same machine, would sign and check. It adds a key and stops none of the attacks above that a digest does not.
- **Check the signatures of adopted images when they are updated:** this stops a takeover of the registry alone. Not every project that we use signs its images, and each has its own identity to check. Worth doing for a project once it signs; not a condition for the pilot.
- **Build all adopted images ourselves:** removes the registries, and many findings of the scan. It is a permanent job for each image.

## Revisit trigger

- The first Kubernetes cluster outside a developer's machine is planned.
- tada's images are built in CI or published, or a second person can deploy.
- An image that we use was compromised.

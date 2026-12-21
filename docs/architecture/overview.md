# Overview of tada (Think, Architect, Develop, Assure)

**What does tada consist of, where does it run, and what keeps it safe?** Three posters for somebody who sees tada for the first time. The [other diagrams](README.md#the-other-diagrams) have the details and the flows. Click a poster to read it at full size.

## The platform

What runs where, and how do the parts talk?

[![The two servers of the pilot with every service, its technology and its connections](platform.svg)](platform.svg)

- **It shows the pilot,** with planned parts dashed. A label tells when a part exists but is not on the pilot yet.
- **A green label on a box** means that the service uses that store. The arrows for these would hide the rest.
- `model-gateway` uses `minio` only to record and replay, which the pilot does not allow.

Details: [services.md](services.md) and [deployment.md](deployment.md).

## The security

What stops an agent that does what an attacker wants?

[![The barriers around an agent, the guards on each way out, the way of a change to the product, and who holds which credential](security.svg)](security.svg)

- **Numbers such as T06** are threats in the [threat model](../threat-model.md#threats). It also says what remains possible.
- **Solid means built and tested,** not that it has worked on a real repository. What must hold before the first one is in [this list](../threat-model.md#before-the-first-run-on-a-real-repository).

Details: [threat-model.md](../threat-model.md), [agent-run.md](agent-run.md) and [promotion.md](promotion.md).

## The package

What is in the repository, and how does it get to each environment?

[![The directories of the repository, the checks, what is built from it, and the environments compared](package.svg)](package.svg)

Details: [README.md](../../README.md), [supply-chain.md](../supply-chain.md), [environments.md](../environments.md) and [dev-parity.md](../dev-parity.md).

## Changing a poster

The posters are SVG files that are written by hand. Change them in a text editor or in a program such as Inkscape, and look at the result in a browser.

- **A box of a service has `data-service`,** and one that is planned also has the class `planned`. A connection has `data-from` and `data-to`. `make test` compares these with [services.md](services.md).
- **No check sees the other text,** such as the guards on `security.svg`.
- **Everything is in the file:** GitHub shows an SVG as an image, which loads no fonts, scripts or other files. Leave room in the boxes, because each machine has other fonts.
- **Leave out versions,** which change every week.
- **A logo needs clear terms** that allow it in a public repository, and a line in [THIRD_PARTY_NOTICES.md](../../THIRD_PARTY_NOTICES.md). Without them, use a neutral icon and the name.

Sources: [compose of the pilot](../../deploy/pilot/platform/compose.yaml), its firewalls, [services.md](services.md), the [threat model](../threat-model.md), [ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md), [ADR-0019](../adr/0019-dex-for-people-and-own-credentials-for-each-run.md), [ADR-0023](../adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md), [ADR-0024](../adr/0024-run-the-platform-server-with-docker-compose.md), [ADR-0025](../adr/0025-a-small-private-github-app-is-tadas-only-credential-for-github.md), [ADR-0026](../adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md), [ADR-0027](../adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md).

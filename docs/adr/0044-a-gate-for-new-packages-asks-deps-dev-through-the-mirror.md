# ADR-0044: A gate for new packages asks deps.dev through the mirror

- **Status:** Proposed
- **Date:** 2026-12-24
- **Deciders:** Martin Starch, by merging it

## Context

Agents pull packages on demand ([ADR-0021](0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md)). Until now nothing looked at a new package except the person who approves (threat [T15](../threat-model.md#t15-malicious-dependencies-of-a-repository)). That person saw a changed lock file, and neither its known vulnerabilities nor its licences. The mode `auto` of [ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md) needs the check to exist first, by the owner's decision of 2026-12-23.

tada is a product for any type of project, so the check may not depend on the tools or the languages of one repository.

## Decision

**An eighth gate, `dependencies`, compares the files that name packages before and after the change. Each new or changed package must be known, public, without a new known vulnerability and under a licence that is allowed. The approver sees the list.**

1. **tada reads the files itself,** from git and without a sandbox. It covers Go, npm (also pnpm) and Python (uv, Poetry, requirements files). Which files it reads is in [internal/gates](../../internal/gates/README.md#packages).
2. **What it cannot read, it does not pass.** A changed lock file of another tool or language, a version that is not fixed, or a package from a git address or another registry fails the gate and is named.
3. **The facts come from [deps.dev](https://deps.dev),** a public service of Google: licences, advisories of OSV and the date of a version, for all three ecosystems, without a login. tada asks for each version that a change adds.
4. **The question goes through `package-mirror`,** at `/deps/`. So the worker, which holds credentials, gets no new way to the internet, and the rule of ADR-0021 holds: only a name and a version go on, and a Go module only if its host is on the list. deps.dev is the sixth fixed address. Its answers are not kept.
5. **A change must not make things worse than `main`.** A vulnerability that the old version has too does not count, or no update could pass that repairs only one of two. A licence that `main` has already for the same package is accepted.
6. **The licences that are allowed are a list in [definitions/licences](../../definitions/licences/common.yaml),** with a file for each repository that needs more. The owner chose it on 2026-12-24: permissive licences, and MPL-2.0. LGPL, GPL and AGPL are not on it. Only a person changes it. It can also record the licence of a package that a person has read, where the registry has none.
7. **An outage is an error and not a failed change.** The step is repeated, and then a person takes over. It costs no try.

## Consequences

- **A package that was made up by a model fails,** because no registry has it. A malicious one that nobody has reported still passes. The approver sees the date of each version, and a new one deserves a look.
- **There is no waiting time for new versions yet.** The gate has the date, so a rule can use it later.
- **Vulnerabilities are looked for only when a package changes.** One that becomes known later in a package of `main` is not found by tada.
- **A few good packages have no licence that a machine can read,** such as pandas. The first change that adds one stops, until a person records the licence.
- **deps.dev sees the names of new packages,** as the registries do. Now this also happens for a run that may not pull: an agent can write names into a lock file, and tada asks for them. Such a name reaches Google and nobody else, so an attacker cannot read it. Accepted.
- **Mirror and worker must be updated together.** Changes that passed the old gates and wait for an approval need a new run, because promotion asks for all eight.
- Changed with this ADR: T10, T15 and O2 in the threat model, [pipeline.md](../architecture/pipeline.md), [services.md](../architecture/services.md), [deployment.md](../architecture/deployment.md) and three posters.

## Alternatives considered

- **`grype` or `govulncheck` in a sandbox,** as `make scan` does for tada itself. They need a database of vulnerabilities inside a sandbox without internet, say little about licences, and `govulncheck` knows only Go.
- **OSV for vulnerabilities and each registry for licences.** Four sources and formats in place of one. PyPI often has the licence only as free text.
- **Ask from the worker directly.** One hop less, but the service with the most credentials would reach the internet.
- **Ask for approval of every new package during the run.** The owner decided against it in ADR-0021: work would stop all the time.
- **Only permissive licences.** Would refuse certifi and lightningcss, which many projects need. **LGPL too** brings duties when a product is given to others.
- **Refuse only licences on a list of bad ones.** A licence that nobody thought of would pass.

## Revisit trigger

- deps.dev is often unavailable, or changes its interface.
- A repository uses another ecosystem or a private registry.
- Good changes often stop because of a licence, or a malicious package got through that was only days old.

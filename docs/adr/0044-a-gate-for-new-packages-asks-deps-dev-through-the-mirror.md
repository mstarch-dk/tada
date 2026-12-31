# ADR-0044: A gate for new packages asks deps.dev through the mirror

- **Status:** Accepted
- **Date:** 2026-12-24
- **Changed:** 2026-12-30, TASK-63.5
- **Deciders:** Martin Starch

## Context

Agents pull packages on demand ([ADR-0021](0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md)). A person who approves sees a changed lock file, and neither the known vulnerabilities of a new package nor its licence ([T15](../threat-model.md#t15-malicious-dependencies-of-a-repository)). When nobody approves ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)), the check has to decide alone.

tada is a product for any type of project, so the check may not depend on the tools or the languages of one repository.

## Decision

**The gate `dependencies` compares the files that name packages before and after the change. Each new or changed package must be known, public, old enough, without a new known vulnerability and under a licence that is allowed. The approver sees the list.**

1. **tada reads the files itself,** from git and without a sandbox. It covers Go, npm (also pnpm), Python and NuGet. Which files it reads is in [internal/gates](../../internal/gates/README.md#packages).
2. **What it cannot read, it does not pass:** a lock file of another tool, a version that is not fixed, a package from a git address or another registry. **For NuGet, a project whose packages change needs a `packages.lock.json` that fits its project files.** A project file names only the direct packages, and a version there means "this one or newer".
3. **The facts come from [deps.dev](https://deps.dev),** a public service of Google: licences, advisories of OSV and the date of a version, for all of these ecosystems, without a login.
4. **The question goes through `package-mirror`.** So the worker, which holds credentials, gets no new way to the internet, and only a name and a version go on.
5. **A change must not make things worse than `main`.** A vulnerability or a licence that `main` has already for the same package does not count. Otherwise no update could pass that repairs only one of two.
6. **The allowed licences are a list in [definitions/licences](../../definitions/licences/common.yaml),** chosen by the owner: permissive ones, and MPL-2.0. LGPL, GPL and AGPL are not on it. A repository can have more.
7. **A new version must be 7 days old,** by the owner's decision of 2026-12-27. The number is in [definitions/package-age](../../definitions/package-age/common.yaml), and a repository can have its own. Without a date, a version does not pass.
8. **A repair of a known vulnerability need not wait, if no version that is old enough has it.** Without this condition, a version of today could come in wherever `main` has an old vulnerability, and most repositories have one.
9. **An outage is an error and not a failed change.** The step is repeated, and then a person takes over. It costs no try.

## Consequences

- **A package that was made up by a model fails,** because no registry has it.
- **A malicious version that nobody finds within the wait still passes.** So does one that looks like a repair, because nobody checks that the code repairs anything.
- **An update of today waits, also a harmless one.** The gate tells the agent how npm and uv choose older versions.
- **The date of a Go module comes from its author** and can be set to any day. npm and PyPI set it themselves.
- **Only the package with the vulnerability is excused.** If its repair needs another version of today, a person takes over.
- **Vulnerabilities are looked for only when a package changes.** One that becomes known later in a package of `main` is not found by tada.
- **A few good packages have no licence that a machine can read,** such as pandas. The first change that adds one stops, until a person records the licence.
- **A .NET repository without lock files needs them before its packages can change.** They bring all its packages into the check at once, so a person best adds them in a change of their own.
- **A lock file of NuGet does not say where a package comes from.** So a project file that names another source does not pass, and `nuget.config` is a protected path.
- **What .NET fetches by itself for a target framework is not checked.** These are packages of Microsoft that no file of the repository names. The approver is told.
- **deps.dev sees the names of new packages,** as the registries do, also for a run that may not pull. An attacker cannot read them there. Accepted.

## Alternatives considered

- **`grype` or `govulncheck` in a sandbox.** They need a database of vulnerabilities inside a sandbox without internet, and say little about licences.
- **OSV for vulnerabilities and each registry for licences.** Four sources and formats in place of one.
- **Ask from the worker directly.** The service with the most credentials would reach the internet.
- **Ask a person about every new package.** The owner decided against it: work would stop all the time.
- **Only permissive licences** would refuse certifi and lightningcss, which many projects need. **LGPL too** brings duties when a product is given to others.
- **Refuse only licences on a list of bad ones.** One that nobody thought of would pass.
- **Let the mirror hide new versions from agents.** Then a repair of today would be hidden too, and a lock file that somebody else wrote would still pass.
- **Show how much a package is used.** The owner decided against it for now: deps.dev counts it only in a test version, and a new version of a well-known package looks unused too.

## Revisit trigger

- deps.dev is often unavailable, or changes its interface.
- A repository uses another ecosystem or a private registry.
- Good changes often stop because of a licence or the wait, or a malicious package got through.

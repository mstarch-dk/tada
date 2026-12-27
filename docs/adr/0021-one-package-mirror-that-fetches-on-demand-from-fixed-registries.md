# ADR-0021: One package mirror that fetches on demand from fixed registries

- **Status:** Accepted
- **Date:** 2026-12-20
- **Deciders:** Martin Starch

## Context

Sandboxes have no internet access ([ADR-0005](0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md)), but builds need packages. A mirror that fetches whatever it is asked for is a way out for private data (threat T10): a Go proxy contacts the host in the module path, so `go get attacker.example/<data>` delivers the data. It is also a way in for malicious packages (T15), and a place where one run could leave something for the next (T23). This is open item O2 of the [threat model](../threat-model.md).

The threat model wanted the mirror to serve only versions that a lockfile on `main` or an approved change names. **The owner decided otherwise on 2026-12-20:** agents pull packages on demand from the start, because work would slow to a crawl if every new package stopped the automation. Gates and approval come later. Whether a run may pull depends on the role of the person who started it.

## Decision

**One service, `package-mirror`, fetches packages on demand from five fixed registry addresses and keeps the files of fixed versions. It is a stock nginx with a configuration file. A run either reaches it or not, depending on who started the run.**

### What it serves

| Ecosystem | Tools tested | Fetched from | Limits |
| --- | --- | --- | --- |
| Go | `go` | `proxy.golang.org`, `sum.golang.org` | Only modules on hosts in [go-hosts.conf](../../deploy/package-mirror/go-hosts.conf) |
| npm | `npm`, `pnpm` | `registry.npmjs.org` | Package data and package files only |
| Python | `uv` 0.14 | `pypi.org`, `files.pythonhosted.org` | As npm |

*Note 2026-12-24: a sixth fixed address, `api.deps.dev`, answers tada's question about the licence and the known vulnerabilities of a version, at `/deps/` ([ADR-0044](0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md)). Nothing from there is kept. Since 2026-12-27 it also answers which versions a package has.*

Everything else is refused: other ecosystems, private registries, dependencies from a git address, and toolchains. Those belong in the image of the environment.

Rules:

1. **A request never chooses a host.** The address is built from a pattern that allows only the characters of package names.
2. **Go modules need a known host.** Google's proxy contacts an unknown host by itself, so the check comes before anything is sent on. The same holds for the checksum database. A host is added by a pull request when a repository needs it and outsiders cannot read its logs.
3. **Nothing else of a request goes on:** no query, header or body, and only `GET` and `HEAD` are accepted. So a run cannot influence what is kept.
4. **Only files that never change are kept.** Lists of versions and Go branches are fetched again every time.
5. **Each pulled package is an event** (`package_pulled`) in the log of the mirror, as JSON.

### How an agent gets a package that is not in a lockfile on main

It installs it: `go get`, `npm install` or `uv add`. The mirror fetches it, and the lockfile shows the public address and the checksum. **No person is asked during the run.** The new package is part of the change that a person approves at promotion, as [ADR-0006](0006-supported-and-refused-task-types-for-the-mvp.md) demands.

### Who may pull

- The right belongs to a role of [ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md). It starts with `admin`, which today is the owner. An `admin` can give it to other roles.
- `orchestrator-worker` looks it up when it starts a run and sets up the forwarder of the run's network. Without the right, the forwarder does not lead to the mirror. The sandbox has nothing that it could change or steal, because there is no token.
- A run without the right still has the locked dependencies of `main`, installed in its environment (TASK-12.8).
- A run that no person started, such as one from a schedule, does not have the right. *Note 2026-12-22: an item that a person released counts as started by that person, also when tada begins it later ([ADR-0038](0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md)). The right is looked up when the run begins. Built on 2026-12-23 in TASK-29.6 [Release and start by itself], for runs that a person starts too: the run stores it, and its sandboxes and gates follow it.*
- The gates of a run have the same right as the run, or they could not install what it added.

This part is designed here and built with the forwarder (TASK-12.5) and the roles.

## Consequences

- **The agent is not stopped by a missing package,** which is the purpose.
- **Accepted risk: an agent can install a malicious package.** Its code runs in a sandbox without secrets and without another way out. The danger is the pull request: only the person who approved it looked at new packages at first. *Note 2026-12-24: a gate now checks each new package for known vulnerabilities and its licence, and shows the list to that person ([ADR-0044](0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md)).*
- **Accepted risk: small leaks remain.** The registries see every name that is asked for. The owner of a public package sees how often it is downloaded, which could carry a few bits. GitHub and the other known hosts see requests for repositories that do not exist.
- **A Go module on an unlisted host fails** with a message that names the list. This can still stop a run, but the common hosts are listed.
- **`uv` support uses a preview feature** (`proxy-index`). An update of `uv` can change it; `make mirror-test` would show it.
- **No code of our own,** but nginx patterns that must stay correct. `make mirror-test` covers them.
- **The mirror knows the address of a caller, not its run.** Each run has its own forwarder, so the worker can match them later.
- TASK-12.5 must make the forwarder to the mirror optional per run. `client.env` has the settings that a sandbox needs.
- It is not in the Helm charts, because kind has no sandboxes yet. *Note 2026-12-20: it is in the chart `tada` since TASK-12.6 [Sandbox provider for Kubernetes].*
- Changed with this ADR: O2, T10, T15 and T23 in the threat model, and [services.md](../architecture/services.md), [deployment.md](../architecture/deployment.md) and [agent-run.md](../architecture/agent-run.md).

### Next step: a tool to pull packages

The owner's idea: an MCP tool, `pull_package`, with vetting built in. The agent asks for a package; the tool checks its age, popularity and known vulnerabilities, records an event and fetches it. The mirror then serves only what was pulled this way or is on `main`. This gives one clear place for rules and for the right of the role.

It is not built now, because tools reach a sandbox through `mcp-gateway` in phase 2 ([ADR-0015](0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md)), and because it must also find every package that the new one needs. It can use this mirror as it is.

## Alternatives considered

- **Only what lockfiles on `main` name, fetched beforehand** by a separate job. The mirror would need no internet at all, which is the safest. Rejected by the owner: a new package would need a pull request by a person first.
- **Athens, Verdaccio and a PyPI proxy:** established, but three services. Athens can refuse by host, but its filter is deprecated. Verdaccio is made to accept packages as well.
- **[git-pkgs/proxy](https://github.com/git-pkgs/proxy):** one program for all ecosystems, with a waiting time for new versions. We found no list of allowed Go hosts in its documentation, and its author calls it a side project. Look at it again for the waiting time.
- **Nexus Repository Community Edition:** covers all three and has routing rules. But it is a large Java service with a database and user accounts, and its free edition limits components and requests.
- **A mirror of our own in Go:** full control, but more code to maintain for the same result.
- **A run token for the mirror,** as ADR-0019 planned: every package manager would need it in its own configuration, where code in the sandbox can read it. The forwarder gives the same answer without one.

## Revisit trigger

- `mcp-gateway` exists: decide on `pull_package`.
- A second person starts runs.
- An agent installs a malicious package, or one that does not exist under the intended name.
- Runs fail often because a Go host is missing from the list.
- A repository needs a private registry or another ecosystem.

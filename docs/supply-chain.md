# Supply chain of tada (Think, Architect, Develop, Assure)

How tada looks after what it is built from and runs on: container images, Go modules, tools and GitHub Actions. This is the answer to [threat T16](threat-model.md#t16-malicious-dependencies-of-tada). Dependencies of the repositories that agents work on are another matter (T15): a [gate](../internal/gates/README.md#packages) checks the new ones in each change, and there too a new version waits some days.

## In short

| Control | Command | When |
| --- | --- | --- |
| Every image has a digest | `make test` | With every change |
| tada's own image has a digest when it is installed | The chart itself; `make helm-lint` tests it | With every install |
| Known vulnerabilities in modules and images | `make scan` | In the weekly round, and before a merge that changes a dependency |
| Newer versions | `make updates` | In the weekly round |
| The round was not forgotten | `make supply-chain-due` | Before every pull request; fails after 14 days |
| A list of contents (SBOM) for each image of the pilot | `make sbom` | In the weekly round, and with every deployment |
| The scan really finds something | `make scan-test` | When a scanner or `dev/supplychain/` changes |

Nothing here runs by itself: no bot has access to the repository, and CI only runs the first line, as part of the unit tests.

## The weekly round

**The owner does it, once a week:**

```bash
make supply-chain  # a few minutes: scan, propose updates, record the date
```

1. The scan fails: [act on it](#when-the-scan-finds-something). The round only counts when it passes.
2. Updates are proposed: [take them](#updates).
3. Commit `dev/supplychain/last-round.txt` together with what changed.

Anybody, also an agent, can run the commands and prepare the pull request. Only the owner merges it.

## Images

Write an image as `name:tag@sha256:digest`. The digest decides what is pulled; the tag says what it is, and `make updates` needs it. Get the digest with:

```bash
docker buildx imagetools inspect alpine:3.24
```

The check reads compose, the charts, all other YAML files, Dockerfiles, and constants such as `IMAGE` and `node_image` in scripts. It also fails when two files use different versions of one image; variants such as `golang:1.27.5` and `golang:1.27.5-alpine` may stand side by side. It does not read `dev/fixtures/` and `docs/`, which hold examples and records of studies and are not part of tada.

[deploy/pilot-images.txt](../deploy/pilot-images.txt) names the images that run on the pilot. Add an image there in the change that deploys it. OpenHands is on it already, although nothing installs it yet. agentgateway runs there since 2026-12-28. tada's own images are in no registry: `deploy/pilot/pilot deploy` copies them over SSH, and the server starts them by digest only. `make scan` does not look at the two that only the pilot has, for `orchestrator-worker` and the migrations ([deploy/pilot/Dockerfile](../deploy/pilot/Dockerfile)). Each deployment builds them anew with Alpine's fixes of that moment, so deploying again is how they get newer ones. Versions of Docker, gVisor and SOPS on the servers are in [versions.env](../deploy/pilot/common/versions.env).

## npm packages

The pages in `web/` need them, most only to build. `web/package.json` has exact versions, and `package-lock.json` the hash of every package. `web/.npmrc` refuses a version that is less than 7 days old and never runs the install scripts of packages. npm runs only in the pinned Node image, without rights and with nothing but `web/` in reach. A new package needs a reason: what runs in the browser of an approver can act as that person.

### The build cache of Go

[deploy/Dockerfile](../deploy/Dockerfile) and [images/agent/Dockerfile](../images/agent/Dockerfile) keep the build cache of Go between builds, in a cache mount of Docker that all worktrees share. It only saves time and is not part of an image: with an empty cache the programs are byte for byte the same, and a release does not need it. The mount has an id of its own, `tada-go-build`, so that builds of other projects on the machine do not write to it. Only use this id in Dockerfiles of tada, and never in a build that runs code of others.

Modules are not in it. `go mod download` stays a layer of its own, which Docker makes again when `go.mod` or `go.sum` changes, and then Go checks every module against `go.sum`. To build without anything from earlier: `docker builder prune` first, which deletes the build cache of all projects.

## The scan

`govulncheck` reads the modules and reports only vulnerabilities that the code can reach. `grype` reads the SBOMs of tada's own two images, with and without git, of the npm packages in `web/package-lock.json`, and of the images on the list. Both fetch the current list of vulnerabilities, and send nothing about tada except the names of Go modules.

Adopted images always contain known vulnerabilities: on 2026-12-20, 200 to 500 in some of them, most without a fix or not reachable. So the scan fails only on what somebody can and should act on:

| Image | Fails on | Why |
| --- | --- | --- |
| tada's own, and its modules | Everything that has a fix | We can update it ourselves |
| `platform` | Critical with a fix | It runs next to credentials |
| `sandbox` | Nothing more than the line below | It runs whatever an agent wants anyway, and holds no credentials |
| Every image | Everything that is [known to be exploited](https://www.cisa.gov/known-exploited-vulnerabilities-catalog) | |

The number of other findings is printed. For the details of one image:

```bash
.tools/grype-*/grype sbom:sbom/<file>
```

### When the scan finds something

The owner acts on it: **within 2 days** when it is known to be exploited, **within a week** otherwise.

1. **Update,** if there is a version with the fix. An urgent fix does not have to be 7 days old. For a module: `go get <module>@<version> && go mod tidy`.
2. **Otherwise look whether it matters here:** is the affected code in use, and who can reach it?
3. **If it does not matter or can wait,** add a line to [accepted-vulnerabilities.txt](../deploy/accepted-vulnerabilities.txt) with the reason and a date, at most three months ahead. The owner accepts it by merging. After the date, the scan fails again.
4. **If it matters and there is no fix,** switch the service off or cut off who can reach it, until there is one.

On a server that is running, an update counts only when it is deployed.

### Flaws that no scanner knows

`pgsty/silo`, the object storage, is a fork of MinIO that publishes its flaws under numbers of its own (`SN-…`). A passing scan says nothing about them, so look at [its advisories](https://silo.pgsty.com/about/security-advisories/) in the weekly round.

### agentgateway

It had 12 advisories in 2026, four of them about calls that escaped the rules (ADR-0015), and stands between a sandbox and the keys of MCP servers. Look at [its advisories](https://github.com/agentgateway/agentgateway/security/advisories) in the weekly round too. On 2026-12-22 one had no version with a fix, GHSA-865q-jmwq-g7g3 (low, tunnelling with an upgrade to HTTP/2). With a new version, compare `proto/agentgateway/ext_mcp.proto` with the one of that version, and run `make mcp-test`. It also shows whether the expressions in its configuration still keep the errors and notifications of a tool server from an agent (T04).

## Updates

```bash
make updates          # show what is newer
make updates APPLY=1  # write the small updates into the files
```

It looks at all images, including Dex, OpenHands and those in the [toolchains](../images/README.md#toolchains), pnpm and Python there, the Go modules that tada imports, the npm packages that `web/package.json` names, the tools in `tools.mk`, GitHub Actions, Tilt and Cilium.

- **Only versions that are at least 7 days old** are proposed, so that others can notice a compromised release first. GitHub tags and some images have no date; look at the release yourself.
- **`MAJOR`** changes the first number or, for example, the version of Postgres. It is never written automatically: read the release notes and plan it. Forgejo stays on its LTS release, 15.
- **`rebuilt`** means that the same tag has new contents, usually fixes in the base image.
- **A renamed image shows nothing:** only the pinned name is asked. The object storage was called `pgsty/minio` until 2026-08-06, and is `pgsty/silo` since.
- Not shown: kubectl and the node image, which follow from the version of kind, and modules that tada uses only indirectly. The scan reports the latter when it matters.

**Test an update before it is merged.** Put it on a branch, and run:

| What changed | Tests, besides those for every pull request |
| --- | --- |
| A Go module | `make scan dev-e2e kind-e2e` |
| Postgres, Temporal or Forgejo | `make scan dev-e2e`, then `make kind-deps kind-deps-check kind-e2e` |
| The object storage (`minio`, image `pgsty/silo`) | The same, `make audit-test recorded-data-test` and `make pilot-test`. Read the release notes on data that an older version wrote, and [try the upgrade](runbooks/update-pilot.md#the-object-storage) when they mention it |
| The package mirror | `make scan dev-e2e mirror-test` |
| Telemetry images | `make scan dev-obs-up dev-obs-smoke` |
| kind, Cilium or the node image | `make kind-down kind-up kind-test kind-deps kind-e2e` |
| Dex | `make scan dev-e2e`: its `TestLogin` logs people in through the Dex of the `auth` profile. `make pilot-test`, because the pilot's compose file names Dex too. By hand, with a GitHub account: `make github-login-test`. The version is in both compose files and `deploy/pilot-images.txt` |
| A Go module for the login | `make scan auth-test dev-e2e`, and `make github-login-test` |
| An npm package or the Node image | `make scan web-test dev-e2e`, and look at the pages in a browser |
| A toolchain or its base image, in `images/toolchains` | `make environment-test`, and `make environment NAME=...` for each environment that uses it, market-radar only once. When the version in the name of a file no longer fits, [give it another one](../images/README.md#add-a-version-or-a-part) |
| OpenHands | `make scan`, and the contract test of the adapter: `make agentrun-test`, also with `SANDBOX_RUNTIME=runsc`. Besides `environment-test`, which builds the agent layer, and `kind-gvisor-test`, which runs the baseline image under gVisor. The version is in `images/agent/Dockerfile`, `dev/baseline/images/` and `deploy/pilot-images.txt` |
| A scanner or `dev/supplychain/` | `make scan scan-test` |
| Something in `deploy/pilot/`, such as Docker, gVisor or Alloy | `make scan pilot-test`, and then [update-pilot.md](runbooks/update-pilot.md) |

`make check` selects these suites by itself. For Dex and OpenHands it goes by the changed line with the image, wherever the image is pinned: `image` in [dev/affected/rules.go](../dev/affected/rules.go). Only what needs a person, such as `make github-login-test` or a run with `SANDBOX_RUNTIME=runsc`, stays by hand. OpenHands publishes a release almost every day, so the 7 days matter most there.

## SBOMs

`make sbom` writes one file in SPDX format per image of the pilot to `sbom/`, tada's own included. Git ignores the directory, because the files are up to 17 MB large and can be made again at any time: the digest in the name fixes the contents, and the old digests are in the git history. The SBOM of tada's own image is named after the image ID, because an image has no digest before it is pushed. It belongs to one build, so whoever deploys it [keeps the file with the deployment](runbooks/update-pilot.md#4-tada-and-the-adopted-images).

To find out whether a package is in use somewhere:

```bash
jq -r --arg name zlib '.packages[] | select(.name == $name) | input_filename + "  " + .versionInfo' sbom/*.json
```

## Signed images

The pilot does without them; they come with the first Kubernetes cluster. Why: [ADR-0020](adr/0020-pin-images-by-digest-and-sign-them-when-a-cluster-can-check-it.md).

## Why no bot

Renovate and Dependabot do the same work as `make updates`, and open the pull requests themselves. Both need access to the repository, and Dependabot does not know `tools.mk` or the list of the pilot. The price of our own tool is that somebody must start it, which `make supply-chain-due` watches. Change this when rounds are late more than twice in a quarter.

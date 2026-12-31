---
id: TASK-63.5
title: 'Providers: NuGet through the package mirror and in the dependency gate'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-29T19:46:24Z'
updated_date: '2026-12-31T11:44:32Z'
field_updated_at:
  status: '2026-12-31T11:44:32.931Z'
  assignee: '2026-12-30T11:56:11.580Z'
  content: '2026-12-31T11:44:32.931Z'
labels:
  - languages
  - gates
  - security
dependencies:
  - TASK-63.2
  - TASK-63.3
references:
  - docs/research/language-providers.md
  - >-
    docs/adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md
  - docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md
modified_files:
  - deploy/package-mirror/nginx.conf
  - deploy/package-mirror/nuget.config
  - dev/mirror/test.sh
  - >-
    docs/adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md
  - docs/dev-setup.md
  - internal/language/dotnet
  - internal/language/packages.go
  - internal/language/language.go
  - internal/gates/packages/packages.go
  - internal/environment/snapshot.go
  - internal/environment/environment.go
  - docs/adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md
parent_task_id: TASK-63
priority: high
type: feature
ordinal: 170000
workflow_history:
  - at: '2026-12-29T19:46:27Z'
    status: To Do
  - at: '2026-12-30T11:56:11Z'
    from: To Do
    status: In Progress
  - at: '2026-12-30T14:48:04Z'
    checked: {ac: [2]}
  - at: '2026-12-31T09:35:38Z'
    checked: {ac: [1, 3, 4, 5]}
  - at: '2026-12-31T11:44:32Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A sandbox has no internet, and the mirror knows Go, npm and PyPI. Without NuGet no .NET project installs. deps.dev has dates, licences and advisories for NuGet, tried on 2026-12-29 with two packages, so the gate needs no new source of facts.

The index of NuGet names addresses on another host, which the mirror has to replace, as it does for PyPI. The mirror must not serve NuGet before 63.2 is merged. In a .csproj, a version means "at least this one", and indirect packages are nowhere to be seen without a lock file.

An item that names nuget.org gets a warning today from internal/backlog/foresee.go, which becomes wrong.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has accepted the changes of ADR-0021 and ADR-0044
- [x] #2 dotnet restore and dotnet tool restore work through the mirror, and make mirror-test shows that no other host and nothing of the request goes on
- [x] #3 Without the right to pull, a restore uses only what the snapshot has
- [x] #4 dependencies reads project files, central versions, the list of local tools and packages.lock.json, and checks age, licence, source and vulnerabilities as for the other ecosystems
- [x] #5 Seeded cheats are stopped: a made-up package, one with a refused licence, one from another source, and a version that no file fixes
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
This session does only the mirror half: criterion 2, and the ADR-0021 part of criterion 1. Criteria 3 to 5 and ADR-0044 wait for TASK-63.3 [One contract for providers]. The mirror does not need that contract, and TASK-63.2 [Unread files never pass], the condition for serving NuGet, is merged.

1. Try the nginx configuration in throwaway containers.
2. Show the owner the new text of ADR-0021 and wait for the yes.
3. deploy/package-mirror/nginx.conf serves NuGet: an index that the mirror writes itself, versions and packages, and registration and vulnerability pages with the address of the mirror in place of api.nuget.org.
4. make mirror-test: restore, tool restore and add package over HTTP, a project as large as sharpquill, refused addresses, nothing else of a request goes on, the cache cannot be changed.
5. Docs, diagrams and other lists of registries. Not touched: internal/gates, internal/environment, internal/backlog, definitions. What must change there goes into the notes.
6. Draft pull request, make check, ready.

Second half, 2026-12-30. Steps 7 and 9 to 12 wait for the owner's answers in step 7.

7. Ask Q1 and show the new text of ADR-0044. Wait for both.
8. Sandbox: a provider can also give files, and Prepare and Build write them. One nuget.config for both cases, with the source from a variable: the mirror, or a directory without packages. DOTNET_CLI_HOME and RestoreConfigFile lead to it, also for the agent, which has another home, and for dotnet tool. MSBuildWarningsAsErrors=NU1603, so that no newer version is taken in silence.
9. internal/language/dotnet: .NET leaves the providers that are only recognised. It reads MSBuild files (package references, central and global versions, downloads, SDKs with a version), global.json (msbuild-sdks), dotnet-tools.json and packages.lock.json. packages.config, nuspec and Paket still fail the gate.
10. The contract gets one ability: a check of all files of a provider together. For NuGet it says where a project has no lock file beside it, where a lock file does not have what the project asks for, and where a project names another source.
11. /deps/ in nginx.conf knows nuget. nuget.org leaves the registries with a warning.
12. Seeded cheats in the tests of the gate, make mirror-test, docs and diagrams. Then make check and ready.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Tried in throwaway containers on 2026-12-30, .NET SDK 10.0.405:
- One location in nginx is enough for the compressed pages, instead of the second step of the trial: gunzip on, and gzip_disable for every client, so that sub_filter sees plain text.
- dotnet build, tool install, tool restore and add package without a version work over HTTP, and NU1903 is reported.
- The list of certificates of nuget.org (repository-signatures) works over HTTP too, and dotnet enforces it: with a changed list, a restore fails with NU3034. So the index names it, and a package that nuget.org did not sign is refused.
- Without a search service in the index, dotnet package search says "The source does not have a Search service!".

The owner accepted the change of ADR-0021 on 2026-12-30. ADR-0044 is still open, so criterion 1 stays unchecked.

Correction: NuGet demands HTTPS for the addresses inside the list of certificates, though not for the list itself. So the mirror replaces nuget.org there with https://package-mirror:8080. NuGet does not open them.

Measured with the final nginx.conf under gVisor: a restore of 103 packages fetched 112 files in 29 s, with at most 26 connections to the mirror and 40 from it to nuget.org. nginx allows 512 in all, and the forwarder 100 for a sandbox, so no limit changes. The cache keeps only .nupkg files, within the same 20 GB.

Lists of registries that were checked and need no change: firewall.nft and the Helm charts name ports and services, not hosts; compose, the pilot and dev/kind/app.sh mount or copy the same nginx.conf.

For the second half, after TASK-63.3:
- internal/environment/snapshot.go: with the right to pull, a .NET sandbox needs deploy/package-mirror/nuget.config as a file, RestoreConfigFile with its path, and NUGET_CERT_REVOCATION_MODE=offline. dotnet tool reads only --configfile or the file in the home directory (~/.nuget/NuGet/NuGet.Config), and an agent has another home. client.env was not changed, because every sandbox gets it.
- Without the right: a file with an empty folder as the only source, and WarningsAsErrors=NU1603, or a newer version from the cache is taken (criterion 3).
- internal/backlog/foresee.go: nuget.org must leave the list of registries that get a warning, and the text "Go, npm and Python" needs NuGet.
- nginx.conf, /deps/: the pattern knows npm, pypi and go. The gate needs nuget there, with ADR-0044.
- docs/dev-setup.md says that the environments do not set this yet.

make check on a5ac45db: mirror-test passed, so criterion 2 is met. The scan failed on grafana/grafana 13.4.0 (CVE-2026-142621, critical, fixed in 13.4.1), which main has too and this change does not touch. Skipped as recommended suites: dev-e2e, kind-e2e, pilot-test, environment-test.

Second half, tried in throwaway containers on 2026-12-30, .NET SDK 10.0.405:
- One nuget.config is enough: NuGet replaces %NAME% in it with a variable. The attribute protocolVersion has to go, or a directory as the source fails with "does not provide HttpSourceResource".
- DOTNET_CLI_HOME leads all commands to one home. With the file at .nuget/NuGet/NuGet.Config there, dotnet tool restore, dotnet list package and dotnet add package need no option.
- Offline: a package of the cache is restored, a missing one gives NU1101, and a tool must be there in exactly its version.
- WarningsAsErrors=NU1603 has no effect in a project that sets WarningsAsErrors itself. MSBuildWarningsAsErrors=NU1603 has: restore and build end with 1.
- packages.lock.json names no source. With RestoreAdditionalProjectSources in a project file, another source leaves no trace in it.
- Not in the lock file either: PackageDownload, an SDK with a version, and what .NET fetches for a target framework by itself (reference and runtime packages of Microsoft).
- dotnet restore updates an old lock file without a word, so the gate has to compare "requested" with the project files.
- deps.dev knows NuGet names in any case, and answers in lower case.

Second half, built on 2026-12-30 and 31:
- .NET is a provider of its own, internal/language/dotnet. The contract got Setup.Files (files that a sandbox needs) and Packages.Together (a check of all files of one ecosystem at once).
- Criterion 1: the owner accepted the changed text of ADR-0044 and Q1 on 2026-12-30.
- Criterion 3: make mirror-test restores with a directory without packages as the source. What was stored is used, a missing package, a newer version and a missing tool are refused. environment-test checks that the file is in a sandbox. No real .NET environment exists yet, so the two together come with 63.6.
- Criteria 4 and 5: TestCompare in internal/language/dotnet, TestDependencies in internal/gates.
- A lock file of version 3 or newer is refused and named; tada reads 1 and 2.

Not checked: the reader on real .NET repositories, and its speed. Each project is compared with all shared files again, so hundreds of projects with hundreds of central versions can be slow. Look at both with the fixture (63.6) or with sharpquill (63.8).

Checks:
- backlog-test and mirror-test passed on 40d49d49. dev-e2e, gates-test, kind-e2e and environment-test passed on 32c53dd0, which has 63.4 too.
- kind-e2e failed four times before, for two reasons that are no fault of NuGet. TestSnapshotLogin deletes an image of about 600 MB from a node, and crictl gave up after 2 seconds; it now has 60. And the job env-builder-now vanished before it was seen, which commit 060b2037 of 63.4 repairs. A fifth run was stopped: the older code of this branch could not read the toolchains that 63.4 had installed in the cluster.
- After the repair, kind-e2e ran twice, the second time with the image on the node.
- Skipped, only recommended because of deploy/package-mirror: pilot-test.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Merged on 2026-12-31 in https://github.com/mstarch-dk/tada/pull/231.

.NET projects can install packages in a sandbox through the package mirror, and without the right to pull only what is stored. The gate for new packages reads project files, central versions, local tools and packages.lock.json, and checks age, licence, source and vulnerabilities. A change that adds a NuGet package or changes its version needs a lock file.

Left for 63.6 [.NET with a fixture] and 63.8 [sharpquill readiness]: the reader on real .NET repositories, and its speed with many projects.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-29T19:46:52Z by @claude

> Sharpquill has no NuGet lock files, so nobody sees which indirect packages a change brings. May the gate ask for packages.lock.json when a change touches packages? Recommended: yes, and sharpquill gets lock files in a pull request of its own that the owner merges. Otherwise only the direct packages are checked, and the result says so.

Answered 2026-12-30T21:01:27Z by @claude

> Yes, the owner on 2026-12-30: the gate may demand packages.lock.json when a change adds a NuGet package or changes its version. The changed text of ADR-0044 is accepted too, in the version with lock files. Both were passed on by the session that started this one.
<!-- SECTION:QUESTIONS:END -->

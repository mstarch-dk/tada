# Sharpquill in a sandbox: what .NET and two Nuxt applications need

Trial for 63.1 [Trial of sharpquill by hand], 2026-12-30. [The study of language providers](language-providers.md) left five questions open, and tada (Think, Architect, Develop, Assure) needs the answers before the contract for providers is written. Sharpquill stands for any project with C#, Node and a database.

## Conclusions

1. **Everything works under gVisor,** with a read-only root and without the internet: 777 tests of the backend, and 242 and 336 of the web applications.
2. **Two such sandboxes do not fit on the sandbox server with plain settings.** With a few settings for .NET two are at the edge, and with the packages in a read-only folder there is room ([below](#do-two-sandboxes-fit)).
3. **NuGet works with a mirror over HTTP,** if a configuration file allows it. A restore needs only two kinds of address there. .NET tools, a new package and vulnerability data need pages that the mirror has to rewrite. One setting makes a restore ten times faster.
4. **NuGet has no switch for "offline".** An empty folder as the only source does the same, with one trap: it can take a newer version than the one that was asked for.
5. **`dotnet test` writes one TRX file for each test project.** So `$RESULTS` must be able to be a directory.
6. **Two system libraries were missing:** ICU, without which .NET does not start, and fontconfig, which explains all 8 failures of 2026-12-18.

## Setup

| | |
| --- | --- |
| Sharpquill | Commit 811e798. The study of 2026-12-29 read 4a18454, one commit earlier |
| Machine | WSL2, kernel 6.6.87.2, 16 CPUs, 21.5 GB. **Another session ran tests during most of it** (load 8 to 26), so those times are too high rather than too low. "Quiet" is a load below 5 |
| Sandbox | The arguments of [docker.go](../../internal/sandbox/docker/docker.go): gVisor, read-only root, no capabilities, user 10001, 4 CPUs, 2,048 processes, no name server, an isolated network, and `/workspace` and `/tmp` in memory |
| Image | Debian 13 with Node 26, and the .NET SDK 10.0.405 copied from Microsoft's image. No system libraries at first |
| Postgres | 17, beside it as a sidecar, also under gVisor |
| Mirror | nginx in a container of its own, for npm and NuGet, with a log of each address |

Not the same as in tada: the mirror stood directly in the network of the sandbox, without the forwarder, and no agent ran.

The packages were installed in one sandbox with the mirror, and packed. All the checks ran in new sandboxes **without a mirror**, from that archive, as in a run of tada.

## Results of the checks

| Check | Result | Reason |
| --- | --- | --- |
| Install, all three parts | Pass | |
| Build of the backend, and of both web applications | Pass | |
| Tests of the backend | 777 of 777 | 769 of 777 without fontconfig |
| Tests of the web applications | 242 and 336, all pass | |
| `eslint` and type check, both applications | Pass | |
| `dotnet format --verify-no-changes` | **Fails:** 87 places | Not a fault of the sandbox: white space and the encoding of files in the code itself. The CI of sharpquill does not run it, so it cannot be the lint command |

**One failure came and went.** When both web applications and the backend ran at the same time on 4 CPUs, one Nuxt test file of `web` failed: "Hook timed out in 10000ms". One at a time, it passed each time. The limit of 10 seconds is fixed in the tests, so a busy server can make a test fail. The report then also has a test more than usual, 243, because Vitest reports the failed hook as a test.

## Time and memory

One step at a time. "Lean" has the first three settings [below](#what-makes-net-smaller), and limits of 2 GiB for memory and 2.5 GiB for the workspace.

| Step | Plain, gVisor | Lean, gVisor | Lean, runc |
| --- | --- | --- | --- |
| Restore of NuGet | 177 and 213 s, or **22 s** with [one setting](#why-the-restore-took-minutes) | | 9 s |
| `npm ci`, one application | 53 and 65 s, 26 s on a quiet machine | | 17 s |
| Build of the backend | 49 s | 68 s, 45 s on a quiet machine | 22 s |
| Tests of the backend | 160 s, with coverage | 87 s, 76 s on a quiet machine | 33 s |
| `eslint`, one application | 10 and 11 s | 8 and 13 s | 4 s |
| Type check, one application | 21 and 22 s | 16 and 21 s | 8 and 10 s |
| Tests, one application | 23 and 25 s, with coverage | 20 s | 7 s |
| Build, one application | 19 and 36 s | 16 and 27 s | 8 and 10 s |
| **Peak of memory, with all files** | **5,569 MiB** | **3,687 MiB** | 3,292 MiB |
| of these, files at the end | 3,608 MiB | 2,194 MiB | 2,194 MiB |
| Peak of memory of Postgres, with its files | 198 MiB | 217 MiB | 147 MiB |
| Processes on the host, peak | 131 | 108 | 138 |

- **All checks together take 5 to 6 minutes under gVisor,** without the install.
- **gVisor is about two times slower than runc here,** where the load was similar: 45 and 22 s for the build, 76 and 33 s for the tests. [market-radar](gvisor.md#the-checks-of-market-radar) had hardly shown a difference in its long test run.
- **Every step in this table passed,** also within the limits of "lean". No process was ended for lack of memory.
- **The highest use came from the type check,** not from .NET, because the files of all three parts are there at the same time.

### Files

| Part, in MB | Plain | Lean |
| --- | --- | --- |
| NuGet packages. 400 of them are SkiaSharp for Windows, which every platform gets | 1,340 | 1,340 |
| `node_modules`, two times | 738 | 738 |
| Caches of NuGet (300) and npm (100) that nothing needs after the install | 400 | – |
| Output of the .NET build | 1,020 | 16 |
| **Workspace after everything** | **3,554** | **2,140** |

The archive with the packages has 2.4 GB, and unpacking it took about 60 seconds here. It came through `docker exec`, and in tada it is in the image, so that number is only a hint. [ADR-0022](../adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md) names more than 30 seconds as a reason to look at it again.

### What makes .NET smaller

| Setting, as variables of the sandbox | Effect |
| --- | --- |
| `MSBUILDDISABLENODEREUSE=1`, `UseSharedCompilation=false` | After a build, .NET leaves three build processes and a compiler running for the next one. They held about 1.3 GB while the web applications were tested |
| `CreateHardLinksForCopyLocalIfPossible=true` and its two relatives for other files | The build copies native libraries for all platforms into the output of two projects, about 1 GB. With hard links they take no space |
| Leave the caches of NuGet and npm out of the snapshot | 400 MB. **Not in tada today:** a snapshot always keeps the whole home directory |
| Packages in a read-only folder outside the workspace (`RestoreFallbackFolders`), and `CreateSymbolicLinksForCopyLocalIfPossible=true` instead of the hard links | The packages take no memory at all. **The workspace of the backend had 46 MB after restore and build, instead of about 1,400 with the first three settings.** |

The settings belong to a provider for .NET, because they are the same for every project.

The last row was tried only with the backend: restore, build, and the 18 tests of the class that had 7 of the 8 failures, all offline. The folder was a read-only mount, in place of a layer of the image. With hard links, the output had 1 GB again, because they do not work between two file systems.

### Do two sandboxes fit?

**Measured** is the use of memory above. **Concluded** is this sum, with the rule of tada: what a sandbox *may* use counts, and all of them get the memory of the server less 1 GiB. The server has [16 GB](../runbooks/set-up-pilot.md).

| In MiB | Plain | Lean | Read-only packages |
| --- | --- | --- | --- |
| Memory for programs | 2,560 | 2,048 | 2,048 |
| Workspace | 4,096 | 2,560 | 1,024 |
| `/tmp`, and the home directory of the agent | 2,048 | 2,048 | 2,048 |
| Postgres with its files | 657 | 407 | 407 |
| Forwarder | 128 | 128 | 128 |
| **One sandbox with an agent** | **9,489** | **7,191** | **5,655** |
| **Two** | **18,978** | **14,382** | **11,310** |

All checks passed with the limits of "lean", for the sandbox and for Postgres. The last column is calculated: no complete run had these limits.

- **Plain: no.** The second run would wait for up to an hour, and then go to a person.
- **Lean: at the edge.** Two take 14.0 GiB, and the server has 15 GiB for them at most. The system sees a little less than 16 GiB, and how much less was not looked up.
- **An agent was not measured.** It needs about 0.5 GB for itself, and more when it builds while something else runs. So "lean" leaves little room.
- **A run beside one of market-radar** fits, by the same sum: 7.0 and 6.6 GiB.
- **Read-only packages: yes,** with 4 GiB to spare. [ADR-0022](../adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md) decided against unpacked files in the image, because `.venv` and `node_modules` must be writable. NuGet only reads such a folder, so this reason does not hold for it. The other one does: tada would have to unpack what a stranger's code made.

**What was chosen,** in 63.8 [Readiness of sharpquill], 2026-12-31: the limits of [the environment](../../definitions/environments/sharpquill.yaml) are a little below "lean", so that two fit without read-only packages.

| In MiB | Limit |
| --- | --- |
| Memory for programs | 1,920 |
| Workspace | 2,560 |
| `/tmp`, and the home directory of the agent | 2,048 |
| Postgres with its files | 457 |
| Forwarder | 128 |
| **One sandbox with an agent** | **7,113** |
| **Two** | **14,226** of 14,336 |

**Measured** in the three rounds of [the report](../readiness/sharpquill.md), under gVisor and without an agent:

- **The sandbox used 4,144 MiB at most,** programs and files together, of the 5,504 that a round of checks gets. The server limits only this sum. 2,235 MiB of it are the files of the workspace.
- **Postgres used 212 MiB at most,** with its files.
- **A round takes 6 to 9 minutes,** and a third of it is the tests of the backend.

A test ([memory_test.go](../../deploy/pilot/memory_test.go)) holds the sum for two. **An agent in sharpquill is still not measured,** so look at the memory of the first runs.

## NuGet behind a mirror

### Which addresses it asks for

A restore of sharpquill, with 122 packages, asked the mirror for these and nothing else:

| Address below `api.nuget.org` | Requests | What for |
| --- | --- | --- |
| `/v3/index.json` | 1 | Says where everything else is |
| `/v3-flatcontainer/<name>/index.json` | 106 | The versions of a package. Can change |
| `/v3-flatcontainer/<name>/<version>/<name>.<version>.nupkg` | 122 | The package. Never changes |
| `/v3-index/repository-signatures/5.0.0/index.json` | 1 | Only if the index names it |
| `/v3/vulnerabilities/index.json`, and the files that it names | 1 | The check for known vulnerabilities. Can be switched off with `NuGetAudit=false` |
| `/v3/registration5-gz-semver2/<name>/index.json` | 1 for each name | `dotnet tool restore`, which sharpquill uses for its report on coverage, and `dotnet add package` without a version |

- **The mirror can write the index itself.** With an index of one line, which names only `v3-flatcontainer`, the restore worked. So nginx needs two patterns for packages, as for npm.
- **The index of nuget.org names 32 services,** also a search on another host. Passing it on unchanged is not possible, because it leads past the mirror.
- **Registration and vulnerability pages contain addresses of `api.nuget.org`, and are always compressed.** nginx has to unpack them before it can replace the address. It worked with a second step in the same nginx. With it, `dotnet tool restore` and `dotnet add package` worked, and the restore reported a real weakness (`NU1903`).
- **Without them, the failure is hard to understand:** both commands say only "Object reference not set to an instance of an object". An agent that adds a package in the usual way would meet this first.
- **At most 25 connections at once,** and 15 with npm. The forwarder allows 100. All three installs at once had 76.

### Why the restore took minutes

All packages had arrived within seconds. Then the sandbox waited for about three minutes, almost without using the processor. A name server of our own showed why: **NuGet checks the signature of each package, and asks the certificate authorities whether a certificate was withdrawn.** That was about 1,900 look-ups of names, nearly all of `ocsp.digicert.com` and `crl3.digicert.com`, and a few of `crl4.digicert.com`, Symantec and `www.microsoft.com`. A sandbox has no name server, and under gVisor each look-up then takes long.

| Restore under gVisor | Time |
| --- | --- |
| As it is | 213 s |
| With the variable `NUGET_CERT_REVOCATION_MODE=offline` | 22 s |
| With a name server that says "unknown" at once | 23 s |

The variable loses nothing here: the authorities cannot be reached in either case, and NuGet accepts that. By its documentation, it still checks the signature itself.

### HTTP, and where the address belongs

- **HTTP is refused** with the error `NU1302`, unless the source has `allowInsecureConnections="true"` in a configuration file. Nothing else that was tried allows it, so a provider needs a file and not only variables.
- **The variable `RestoreConfigFile` names this file.** NuGet then reads no other, **also not a `nuget.config` in the repository.** So a change in the repository cannot lead a restore to another source.
- **It counts for restore, build and `dotnet add package`.** `dotnet list package` and `dotnet nuget` do not know it, and `dotnet tool restore` got the file with `--configfile`.
- **A file in the home directory** (`~/.nuget/NuGet/NuGet.Config`) counts for all commands. But a `nuget.config` of the repository adds its sources, and one unknown source without an answer makes the restore fail. An agent has another home directory, so it would need the file too.
- **A file for the whole machine is not enough:** NuGet then makes one in the home directory by itself, with `nuget.org` in it.

### Offline

No variable says "offline" as with npm, Go or uv. A configuration file with an empty folder as the only source has the same effect:

| Case, with an empty folder as the source | What happens |
| --- | --- |
| The exact version is in the cache | Works, 7 s |
| The package is not there | `NU1101`, "Unable to find package", 6 s. Clear and quick |
| **Another, newer version is in the cache** | **Works, with the warning `NU1603`: it takes the newer version** |
| A version such as `10.*` | Fails, although a matching one is in the cache |

Without any setting, and without a network, a package from the cache works too, but takes 14 s and warns that the vulnerabilities could not be read.

**A version in a project file means "this one or newer".** So the code can be tested with another version than it names. `WarningsAsErrors=NU1603` as a variable stops this: the restore then fails. A project that sets `WarningsAsErrors` itself could override it; that was not tried.

### Lock files

Sharpquill has none. `RestorePackagesWithLockFile=true` as a variable makes a `packages.lock.json` with each version, also of packages that others need, and a hash of the content. `dotnet list package --include-transitive --format json` gives the same list without the hash. **A project file alone names only the direct packages.** For sharpquill these are 28, of 122 packages that a restore fetches.

## Reports of tests

### Where TRX goes

`dotnet test --logger trx --results-directory <directory>` writes there, and makes the directory. Tried with two small test projects in one solution:

| Setting | Two projects give |
| --- | --- |
| `--logger trx` | Two files. The names have the time in them |
| `--logger "trx;LogFilePrefix=p"` | Two files |
| `--logger "trx;LogFileName=r.trx"` | **One file. The second project overwrites the first, with a warning and exit code 0** |
| Variables `VSTestLogger=trx` and `VSTestResultsDirectory=<directory>` | As the first, without a change in the command |

- **tada must read all `*.trx` in a directory.** Today `$RESULTS` is one file.
- **A test process that crashes leaves a file with 0 tests** and `outcome="Failed"`. All tests of the project are missing. The exit code is 1. So a file without tests must count as a failure, although the other files are good.
- **The file says which project it belongs to,** as the path of the DLL.
- **Not tried:** the newer Microsoft.Testing.Platform, which a repository can choose in `global.json`. By its documentation it has other options for reports.

### Names of tests

A TRX file has two names for each test: the one that is shown (`testName`), and the class and method (`TestMethod`).

| Test | Shown name | Class and method |
| --- | --- | --- |
| Normal | `Same.Space.Child.Plain` | `Same.Space.Child`, `Plain` |
| With parameters | `Same.Space.Child.Long(s: "aaa…"···)` | `Same.Space.Child`, `Long` |
| In a class inside a class | `Same.Space.Child+Nested.Inner` | `Same.Space.Child+Nested`, `Inner` |
| Inherited from another class | `Same.Space.Child.Inherited` | **`Same.Space.Base`**, `Inherited` |
| With a name of its own | **`a name in words`** | `Same.Space.Child`, `Renamed` |

- **Class and method lead to the code, and the shown name does not always.** 297 of the 777 have parameters.
- **Shown names are not unique.** Long parameters are cut after 50 characters, so two tests had the same name. Two projects can also have the same names. Sharpquill has 7 names that are cut, and no double one. tada keeps the worst outcome of a name, which is safe, but a test that disappears behind its double is not seen.
- **No file is named.** A test belongs to a namespace and a class, and C# does not tie them to a path. In sharpquill, 56 of 58 test classes are where their name says, and two share a file with another class. All 58 were found by searching for the namespace and the class.
- **Vitest names the file,** from the directory of the application: `../layers/shared/test/nuxt/ArticleLayout.test.ts`. So the code that both applications share gives 183 tests with the same names in both reports. Results have to stay separate for each command, as they are today.

## System libraries

| Library (Debian 13) | Without it | Needed by |
| --- | --- | --- |
| `libicu76` | No `dotnet` command starts | .NET itself, in every project |
| `libfontconfig1` | 8 tests fail: `libSkiaSharp` does not load | SkiaSharp, in this project |

- **Microsoft's image has ICU, but not fontconfig.** So the trial of 2026-12-18 met only the second.
- **`ldd` finds this without running a test:** of the native libraries in the packages, only SkiaSharp had something missing. The .NET runtime also lacks `liblttng-ust`, which is only for tracing, and works without it.
- **Kerberos (`libgssapi-krb5-2`) was not needed** by the tests, although the image of the product installs it.
- **The names change with the version of Debian:** `libicu76` here, `libicu74` on Ubuntu 24.04.

## What this changes in the proposal

The three layers of [the proposal](language-providers.md#the-proposal-three-layers) hold. The contract, 63.3 [One contract for providers], has to take this into account:

1. **Files, not only variables.** A provider needs a configuration file outside the checkout, in one form with the mirror and one offline. Variables come on top, such as `NUGET_CERT_REVOCATION_MODE`.
2. **`$RESULTS` can be a directory,** with one file for each project. An empty file among good ones is a failure.
3. **A test has two names:** one to compare results, and one that leads to the code. Which file it is in must come from the code.
4. **"Offline" is a result, not a switch.** The provider says how it is reached.
5. **Settings that save memory** belong to the provider, and perhaps a folder that is read-only and not in the workspace.
6. **What to leave out of a snapshot** is for the provider to say. And `keep` needs the `obj` directories of .NET and `.nuxt`, or the install has to be repeated offline.
7. **System libraries have two sources:** those of the ecosystem, such as ICU, and those of one project, such as fontconfig.

For the later tasks:

- **63.4 [Toolchains from parts]:** the .NET SDK can be copied from Microsoft's image to Debian. Only ICU has to be added.
- **63.5 [NuGet in the mirror and the gate]:** two patterns are enough for packages. Tools and vulnerability data need two steps in nginx. Without lock files the gate has to ask for the complete list, and must see `NU1603`.
- **63.8 [Environment for sharpquill]:** `dotnet format` cannot be the lint command. The limits of "lean" are a start. Two such runs at once need the read-only packages, or a decision that one is enough.

### ADRs

No ADR was changed. Two would need the owner's yes for a change:

| ADR | Why |
| --- | --- |
| [0021](../adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md) | It names the ecosystems of the mirror. NuGet is new, and pages that are rewritten are too |
| [0022](../adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md) | Two of its reasons to look again are close: the time to unpack, and memory that limits the number of runs |

## Not examined

- A real server, an agent at work, and two sandboxes at the same time
- The minimum of coverage that the CI of sharpquill checks. The tests ran with coverage, but the result was not compared
- Flaky tests, beyond the one above. The tests of the backend ran five times in all, and no test changed its result without a reason
- The Docker images of sharpquill

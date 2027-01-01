# Adding .NET: what a new language costs

Record of 2026-12-31, for 63.6 [.NET with a fixture]. .NET is the first language that came to tada (Think, Architect, Develop, Assure) after [the contract for providers](../adr/0053-a-core-that-names-no-language-and-a-provider-for-each-ecosystem.md). It shows what the next one will cost, and whether the promise holds that a language is added in one place.

## Conclusions

1. **Nearly all of it is in one place.** The provider has 970 lines of Go, and 360 of tests. Three quarters read packages.
2. **The core did change, seven times, but never for .NET alone.** Each change is for any language: files in a sandbox, a check over several package files, several reports for one command. The next language should need fewer.
3. **Three places beside the provider change for every new language:** the image, the package mirror and the list of protected paths.
4. **The surprises were in the tools, not in tada.** Each was found only by running them, and four could have let something through in silence.

## What it took

| Part | Size | Where |
| --- | --- | --- |
| Packages: project files, central versions, lock files, tools | 721 lines | [packages.go](../../internal/language/dotnet/packages.go), [scope.go](../../internal/language/dotnet/scope.go) |
| Test results, as TRX | 141 lines | [results.go](../../internal/language/dotnet/results.go) |
| Lists of files, settings of a sandbox | 110 lines | [dotnet.go](../../internal/language/dotnet/dotnet.go) |
| Toolchain | 5 lines | [dotnet-10.0](../../images/toolchains/dotnet-10.0.Dockerfile) |
| Package mirror | 50 lines | [nginx.conf](../../deploy/package-mirror/nginx.conf), [nuget.config](../../deploy/package-mirror/nuget.config) |
| Trial by hand before all of it | | [sharpquill in a sandbox](sharpquill-trial.md) |

A reader of tests is not in it. Those of Go and Python have 850 and 2,000 lines, and the owner wants no more of them.

**A language whose tools write JUnit and have one kind of lock file will cost much less.** Node has 250 lines.

## Which places outside the provider had to change

| Place | Why | For the next language |
| --- | --- | --- |
| [images/toolchains](../../images/README.md#add-a-version-or-a-part) | The SDK, and ICU, without which nothing starts | **Yes,** a file for each version |
| [nginx.conf](../../deploy/package-mirror/nginx.conf), with [ADR-0021](../adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md) | A new registry, and pages with addresses that lead past the mirror. Also the way to deps.dev | **Yes,** if it has a registry |
| [common.txt](../../definitions/protected-paths/common.txt) | Files that no agent may change. The rules on the git hosts are made from it | **Yes** |
| [languages.go](../../internal/language/languages/languages.go) | One line that lists the provider | **Yes** |
| [ADR-0044](../adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md) | The gate may demand a lock file | Only for a new rule |
| `Setup.Files` in the [contract](../../internal/language/language.go), and who writes them | NuGet takes a source over HTTP only from a file | No |
| `Packages.Together` | A project file and its lock file have to be compared | No |
| `Report.Ending`, and a directory as `$RESULTS` | `dotnet test` writes a file for each project | No |
| The [readiness report](../../internal/environment/readiness.go) | Two commands can have a test with the same name. The last one won, and now the worse one does | No |
| Tests that go through all fixtures: [verify.sh](../../dev/fixtures/verify.sh), [the mirror](../../dev/mirror/test.sh), [the seed](../../dev/seed/expected.json) | They knew one package manager for each repository | Only with another fixture |

## What only a trial showed

| What | Why it matters |
| --- | --- |
| **A test process that crashes half way leaves a report in which every test passed** | Only the exit code and a sentence in the report tell. The reader takes such a file as an error |
| **NuGet replaces a version that is missing by a newer one, and has two codes for that:** `NU1603`, and `NU1601` where a lock file is | 63.5 [NuGet in the gate] stopped only the first. The projects with a lock file, which the gate asks for, were tested with another version than they name, with a warning only |
| **Two cases of a theory can have the same name,** because xUnit cuts long values and shows objects by their type | One could disappear behind the other. The second now ends with `#2` |
| **A name that a person gives to a test need not be the only one** | tada puts class and method before it |
| Each test framework names its tests in another way in the same format | xUnit, NUnit and MSTest were tried. All now begin with the class |
| A build leaves three processes with 540 MB, even for this small fixture | They are switched off. The build then took 9.6 instead of 7.4 s |
| A download is kept twice, and .NET makes a key for HTTPS in the home directory | Both would be in every snapshot. The first was 25 MB here, and 300 in sharpquill |
| `dotnet` does not start when the home directory of `HOME` is missing | Its error speaks of a mutex, and not of a directory |

## The fixture under gVisor

From [the report](../readiness/dotnet-node-bookings.md), with 2 CPUs and no package source:

| Step | Seconds in each of four rounds |
| --- | --- |
| Build of both parts | 33 to 38 |
| Lint of both parts | 30 to 44 |
| Tests in C#, with Postgres | 20 to 23 |
| Tests in TypeScript | about 1 |

## Not examined

- **The newer Microsoft.Testing.Platform,** which a repository can choose in `global.json`. It has other options for reports, and perhaps other names.
- **Packages in a read-only folder.** By [the trial](sharpquill-trial.md#do-two-sandboxes-fit) it saves the most memory, but tada would have to unpack them outside a sandbox. It is a question for 63.8 [Environment for sharpquill].
- **.NET Framework, F# and Visual Basic.** The lists have their files; nothing was run.

Answered in 63.8 [Readiness of sharpquill], 2026-12-31:

- **Large solutions.** With 300 central versions, the reader takes 0.6 seconds for 100 projects and 2.6 for 400. Before, it read the central versions again for each package, and 400 took 15.
- **A real repository.** It reads all 15 files of sharpquill that name packages, in 13 to 27 milliseconds. A new version without its lock file does not pass, and with it the gate finds one change.

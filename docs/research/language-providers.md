# Any kind of project: where tada is tied to a language, and what a provider would hold

Study of 2026-12-29, at commit 123aa5f6. It asks what tada (Think, Architect, Develop, Assure) needs in order to work on a project such as [sharpquill](https://github.com/mstarch-dk/sharpquill), a content management system in C# and TypeScript. Sharpquill is an example here: the question is what any other project would meet.

**The design below is a proposal.** The epic 63 [Any kind of project] turns it into tasks, and each change of an ADR still needs the owner's yes.

## The answer

1. **Most of tada is general already.** Runs, sandboxes, services, the comparison of results and approvals do not care about the language.
2. **What is not general is spread over about ten places,** as fixed lists and as `if` for Go or Python.
3. **In some of them tada is silent about what it does not know,** and a gate looks green. That is the most important finding, and comes first.
4. **Three layers would separate it:** a core that names no language, a provider for each ecosystem, and the environment file of each repository.

Decided by the owner on 2026-12-29:

- Providers are Go code in tada, compiled in. No plugins from outside, and not only data files.
- The proof is two changes by tada that are merged in sharpquill, one in C# and one in its web applications.
- The gate `test_integrity` is not copied to more languages. A draft epic, "Cross-language test integrity", describes that problem for later.

## How sure this is

| Source | How it was used |
| --- | --- |
| The code of tada | Read. The files that no list knows were tried with the functions of the gates |
| Sharpquill at 4a18454 | Its files, CI and settings were read. **Nothing was built or run** |
| [The trial of 2026-12-18](pilot-candidates.md#test-results) | Its numbers for sharpquill. It did not use tada's sandbox, a mirror or gVisor |
| deps.dev and nuget.org | Asked for two packages and the index: both answer without a login |

## What sharpquill has that the other projects have not

| | Sharpquill | Known to tada from |
| --- | --- | --- |
| Languages | C# on .NET 10, TypeScript and Vue on Node 26 | Go, Python, Node 22 |
| Build roots | Three: `src/backend`, `src/frontend/web`, `src/frontend/admin`, with code that both web applications share | market-radar has two |
| Service for the tests | Postgres, with an address from a variable | The fixture `go-postgres-ledger` |
| Test reports | xUnit through `dotnet test`, and Vitest | JUnit from Vitest |
| Packages | NuGet **without lock files**, npm with them | Lock files everywhere |
| System libraries | SkiaSharp needs some that a plain image does not have | None needed so far |
| Checks only in CI | Minimum of coverage, audit of packages, four Docker images | – |

**Several build roots need nothing new.** A command is a line for bash, so `cd src/backend && dotnet build` works.

## Where tada is tied to a language

| Area | Today | Place |
| --- | --- | --- |
| Toolchain | One fixed image for each combination. Sharpquill needs .NET and Node 26, and tada itself Go and Node | [images](../../images/README.md) |
| System libraries | No place for them | [images](../../images/README.md) |
| Caches and offline switches | One list for Go, uv, npm and pnpm | [snapshot.go](../../internal/environment/snapshot.go) |
| Fixed date | The path of one library, which only `python-node` has | [snapshot.go](../../internal/environment/snapshot.go) |
| Package mirror | Go, npm and PyPI | [nginx.conf](../../deploy/package-mirror/nginx.conf), [ADR-0021](../adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md) |
| Files that name packages | Readers for the same three | [packages](../../internal/gates/packages/packages.go), [ADR-0044](../adr/0044-a-gate-for-new-packages-asks-deps-dev-through-the-mirror.md) |
| Test reports | JSON of Go, and JUnit. One file for each command | [results.go](../../internal/environment/results.go) |
| Names of tests in a report | Go. Everything else is read as pytest | [existing.go](../../internal/gates/existing.go), [criteria.go](../../internal/gates/criteria.go) |
| Reading tests | Go and Python | [integrity](../../internal/gates/integrity/integrity.go), [ADR-0045](../adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md) |
| Files that steer gates, installed files, lock files | Mixed lists | [files.go](../../internal/gates/files.go), [size.go](../../internal/gates/size.go) |
| Protected and refused files | Mixed lists | [protected-paths](../../definitions/protected-paths/common.txt), [refused-files](../../definitions/refused-files/common.yaml) |
| Registries that an item may name | A list of those that the mirror does not have | [foresee.go](../../internal/backlog/foresee.go) |

## Where tada is silent

**Closed on 2026-12-30 by 63.2 [Files that tada cannot read].** The table is what was found on 2026-12-29. What happens now is in [the gates](../../internal/gates/README.md#packages).

ADR-0044 says that what tada cannot read, it does not pass. That holds only for the names in its list:

| Changed file | What happens today |
| --- | --- |
| `packages.lock.json`, `Cargo.lock`, `Gemfile` | `dependencies` fails, as it should |
| `*.csproj`, `Directory.Packages.props`, `Cargo.toml`, `composer.json` | **`dependencies` does not see it,** so a new package goes through without a word |
| `nuget.config`, which says where packages come from | Not protected. `.npmrc` and `pip.conf` are |
| `*.runsettings`, `global.json`, `.editorconfig` | Not protected and not named, although they can change which tests run, which compiler, and what a linter finds |
| `*.csproj`, `*.props`, `*.targets` | Can run commands during a build. The approver is not told, as they are for a `Makefile` |
| Cryptography in C# | The rule R5 knows Go, Python and JavaScript |

No environment uses these ecosystems, so nothing is exposed today. **It has to be closed before the mirror serves NuGet.**

## The proposal: three layers

| Layer | Knows | Changes when |
| --- | --- | --- |
| **Core** | Runs, sandboxes, gates, the comparison of results, approvals. It names no language | tada changes |
| **Provider,** one Go package for each ecosystem: `go`, `python`, `node`, `dotnet` | Its part of a toolchain, caches and offline settings, registry, files that name packages, formats of reports, names of tests in reports, and which files are risky, installed or generated | A language is added |
| **Repository,** its [environment](../../definitions/environments) | Toolchains and versions, system libraries, commands, services, limits | A repository is added |

1. **A provider does not build, lint or test by itself.** These commands differ between two repositories in the same language, so they stay in the environment. The provider makes them work, and reads what they leave.
2. **The lists of risky files of all providers count in every repository.** Then nothing depends on a guess of the language, and no file escapes because a language was not declared.
3. **An ability can be missing, and tada says so.** A provider that cannot read tests is useful. The result names what was not checked, and is never just green.
4. **A provider is code that decides about gates,** so it is a protected path, like the gates.

### Not proposed

| What | Why not |
| --- | --- |
| Providers as programs or containers of others | A new border of trust around code that decides whether a gate passes, for one user |
| Providers as data only | Reading lock files and reports needs code |
| Finding out the language of a repository | A person describes the environment anyway, and a wrong guess would open a gap |
| Running only the parts that a change touches | The tests of sharpquill took about 80 seconds together. Look again when a repository is slow |
| Private registries | No repository needs one |

## What stays out of reach

- **Migrations, style sheets, Dockerfiles, deployment and security-sensitive code are refused** ([ADR-0006](../adr/0006-supported-and-refused-task-types-for-the-mvp.md)), and sharpquill has much of each. The rule for migrations covers its whole project `migrations`, so even an update of a package there is refused. How much of its real work is left shows only in use.
- **Style inside a Vue file is not seen.** Neither a `<style>` block nor a class of Tailwind is in a file that R4 names.
- **No Docker image is built in a sandbox.** The CI of the product checks those.
- **Tests in C# and TypeScript cannot be told apart.** So `criteria` says "not shown" for each criterion, which only warns, and a changed test needs a person. That the old tests pass with the new code is still checked, in any language.

## Not known yet

The trial, 63.1, has to answer these before the contract is written. **It did on 2026-12-30:** [sharpquill in a sandbox](sharpquill-trial.md).

- Memory. Every file in a sandbox is in memory, and sharpquill has two sets of Node packages, NuGet packages and Postgres. Do two such sandboxes fit on the server?
- Does .NET work under gVisor, with a read-only root?
- Does NuGet accept a mirror over HTTP, and how is it told to stay offline?
- Can `dotnet test` write its own format, TRX, to a place that tada chooses, also for several projects?
- Which system libraries are missing?

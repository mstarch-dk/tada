# Add a language

tada (Think, Architect, Develop, Assure) works on any kind of project. All that it knows about a language is in one provider: Go code in [internal/language](../internal/language/language.go). The rest of tada is the core, and it names no language. The decision is [ADR-0053](adr/0053-a-core-that-names-no-language-and-a-provider-for-each-ecosystem.md).

| Provider | Today |
| --- | --- |
| [Go](../internal/language/golang/golang.go), [Python](../internal/language/python/python.go) | Reads packages and tests, and knows how a test is named in a report |
| [Node](../internal/language/node/node.go) | Reads packages |
| [.NET](../internal/language/dotnet/dotnet.go) | Reads packages, and test results as TRX |
| [Rust, Java and others](../internal/language/unread/unread.go) | Only recognised. A changed file that names packages does not pass |

**A repository in a language without a provider works too:** its commands are in its [environment](../internal/environment/README.md#add-a-repository). tada then knows less about a change, and most of what it does not check it can only name.

## What a provider can do

Each part is optional. The fields are explained in [language.go](../internal/language/language.go) and [packages.go](../internal/language/packages.go).

| Field | What it is for | Without it |
| --- | --- | --- |
| `Sandbox` | Caches and settings of the tools, as variables and files, and how they are kept from the network | The tools use their own defaults, and can look for a network that is not there |
| `Report` | A format for the results of tests that is not JUnit. `Ending` is that of its files, for a command that leaves several | The tests must write JUnit |
| `Tests` | How a test in the code is named in the results | The path of its file with dots, as most tools do |
| `Tests.Reader` | Tells the tests in a file apart, and finds what they use, for `test_integrity` and `criteria` | `test_integrity` passes only new lines, and a changed test needs a person. `criteria` shows no criterion |
| `Packages` | Reads the files that name packages, and knows their registry | A change to a file in `Unread` fails the gate `dependencies` |
| `Unread` | Files that name packages and that nothing reads | **Nobody notices a new package.** So give at least this |
| `Steering` | Files that can change what a gate runs | The approver does not get their names |
| `Installed` | Where package managers put dependencies | A change can replace what tada installed |
| `Written` | Lock files | Their lines count for the size of a change |
| `Protected` | Files that no agent may change | An agent can switch off a linter or leave out tests |
| `Cryptography` | Lines that use it, for the type R5 | tada does not refuse such a change |
| `Hosts` | Registries that the package mirror does not have | A run finds out by itself that it cannot fetch from there |
| `Elsewhere`, `Copies` | Places with packages that nothing reads | The approver is not told |

**The tools themselves are not here:** they are a [part of the toolchains](../images/README.md#add-a-version-or-a-part), and an environment names it.

Nothing here builds, lints or tests. Those commands differ between two repositories in the same language, so they are in the environment of the repository.

**Do not write another reader of tests.** Go and Python have one of 850 and 2,000 lines, and the owner wants no more: that the old tests pass with the new code is checked in every language.

**What it cost to add one** is written down for .NET: [Adding .NET](research/adding-dotnet.md).

## Steps

1. **Begin with the lists.** Add a provider to [unread.go](../internal/language/unread/unread.go), or give it a package of its own beside `golang` when it reads something. Then add that to [languages.go](../internal/language/languages/languages.go).
2. **Fill `Words`** with the names of the language and its tools. A test then fails if the core has one of them, or a file from the lists.
3. **Leave out what other projects use for something else,** such as `project.json`. The lists count in every repository.
4. **Write the protected files into [common.txt](../definitions/protected-paths/common.txt) too,** and run `make codeowners`. The git hosts are set up from that file, so a server administrator must then [bring the rules of each installation up to date](runbooks/protected-paths.md).
5. **For a reader of packages,** the package mirror needs the registry. Add cases to `TestCompare` in [packages_test.go](../internal/gates/packages/packages_test.go), also for an entry that has the name of a known package and the address of another. When one file says too little, such as a project file whose lock file is beside it, compare them in `Together`. A reader returns an error for what it does not understand.
6. **For a format of reports,** let the tools themselves write examples, also of a test process that crashes in the middle. A report that is incomplete must be an error, even if every test in it passed. Two cases that look the same need two names.
7. **For the settings in `Sandbox`,** build something in a sandbox and look what is left: processes, and files in the home directory, which a snapshot keeps.
8. **Run** `go test ./internal/language/... ./internal/gates/...`, and then `make check`.

`/internal/language` is a protected path, because a provider decides whether a gate passes. So no agent changes one, and the owner approves each change.

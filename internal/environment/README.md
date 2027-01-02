# internal/environment

Gives each repository that tada (Think, Architect, Develop, Assure) works on a place where its code builds and its tests run. The decision is [ADR-0022](../../docs/adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md), the threat [T23](../../docs/threat-model.md#t23-cache-and-snapshot-poisoning).

| Word | Meaning |
| --- | --- |
| **Specification** | What a repository needs: a file in [definitions/environments](../../definitions/environments/), built into the binary |
| **Toolchains** | Languages, package managers and linters, as reviewed parts in [images](../../images/README.md#toolchains). They make up the image to start from, with the system libraries of the repository |
| **Snapshot** | The toolchains with the dependencies of one commit installed. An image that cannot change |
| **Environment** | A sandbox made from a snapshot, for one run |
| **Report** | How well the repository works without a person, in [docs/readiness](../../docs/readiness/) |

The agent and the [gates](../gates/README.md) of the [bug-fix flow](../pipeline/README.md) use the same snapshot. `make environment-test` shows an agent run in a snapshot, with its hash in the manifest.

## Build a snapshot or a report

[env-builder](../../cmd/env-builder/main.go) is the job. It needs Docker, git, a package mirror and the internet:

```bash
make environment NAME=go-stockroom    # snapshot and report; GITHUB_TOKEN=$(gh auth token) lists the secrets of CI
make environment-test                 # about 7 minutes, with the fixtures and the fake agent
```

Both use a package mirror of their own and do not touch the local stack. The first uses gVisor, the test does not; `SANDBOX_RUNTIME=runc` or `runsc` changes that.

How a snapshot is made:

1. The default branch is cloned, and nothing else of the repository. A commit that is not on it is refused.
2. The commands under `install` run in a sandbox that reaches only the package mirror. The job passes it no credentials.
3. The home directory, with the caches, and the directories under `keep` come out as one tar.
4. The tar goes into an image as it is. Nothing unpacks it outside a sandbox. With `-agent`, the image also gets `/opt/tada` from the image of the agent (TASK-12.7).

The ID of that image covers the toolchains, the system libraries, the dependencies, the specification, the commit and the agent. `Snapshot.SHA256()` is this hash, for `run_manifests.environment_sha256`. Every build gives a new one, also from the same commit.

### Where snapshots are

| | Docker: `Images` | A cluster: `Registry` |
| --- | --- | --- |
| **Place** | The daemon that runs the sandboxes | A repository in an image registry |
| **The newest** | The newest image with the label `tada.environment.latest` | The tag with the name of the specification |
| **Hash** | The ID of the image | The digest in the registry, so another one for the same snapshot |
| **Made by** | `env-builder build`, started by a person | `env-builder publish`, a CronJob in the cluster |
| **Withdraw** | Remove the image | `env-builder withdraw`, [below](#in-a-cluster) |

`run_manifests` shows which runs used a snapshot. `Registry` reads with [a login that may do nothing else](../../docs/environments.md#the-login-for-reading-snapshots), from a file that may change at any time. A refused login is an error of its own, and never `ErrNoSnapshot`.

While Docker moves the tag of a snapshot to a new image, no image has it for a moment. `Images` then looks again for up to two seconds before it says that there is none. An image that has lost its tag is never used, so a withdrawn snapshot does not bring back the one that it replaced. In a registry, a tag has no such moment.

### In a cluster

A CronJob runs `env-builder publish` with the repositories of `envBuilder.repositories` ([ADR-0022](../../docs/adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md)). For each one it:

1. clones the default branch, and stops if the newest snapshot is of its tip, with the same specification, toolchains and agent;
2. installs in a sandbox of its own namespace (`envBuilder.namespace`, a second release of `tada-sandboxes` that opens only `package-mirror`);
3. puts the image together without Docker, as a `Publisher`: the layers of the toolchains and of the agent, copied from the registry of tada's images, and one with `/dependencies.tar`;
4. pushes it with a tag of its own, `<name>-<time>-<commit>`, and only then moves the tag `<name>` to it.

- **A build that fails or is stopped leaves the snapshot before in use,** because the tag `<name>` moves last. The next run of the job tries again. One repository that fails does not stop the others.
- **Only the job may write.** Its login is in the Secret `snapshot-writer`, which no other pod mounts, and the registry refuses writes without it. The worker and the nodes read with the login in `snapshot-reader`, and without one the registry answers nothing. In kind a front with nginx asks for both ([dev/kind/snapshots-registry.sh](../../dev/kind/snapshots-registry.sh)), and `make kind-policies` shows it.
- **The toolchains must be in the registry of tada's images,** as `tada-toolchain:go-1.27_<hash of the Dockerfile>`, which `env-builder toolchain <name>` builds, and the agent as the stage `layer` of [images/agent/Dockerfile](../../images/agent/Dockerfile), with its digest in `envBuilder.agent`. In kind `make kind-app` pushes both. A new agent or toolchain gives new snapshots at the next run.
- **A fixture comes from a git host there,** `envBuilder.fixtures.url`: in kind the stand-in, with a token that git sends to that address alone.
- In kind it runs every five minutes, and `make kind-snapshots` starts it at once and waits.

**To withdraw a snapshot,** delete it with the login of the job; the newest of the others with the same name then takes its place, and without one runs find none and say so:

```bash
SNAPSHOT_REGISTRY=http://localhost:5002 SNAPSHOT_REPOSITORY=localhost:5002/tada-environment SNAPSHOT_LOGIN=<directory with user and password> \
  go run ./cmd/env-builder withdraw localhost:5002/tada-environment@sha256:...
```

In kind, the directory gets `user` and `password` from the Secret `snapshot-writer`. A repeat of a run that used the snapshot then fails. If the bad one came from the tip of the default branch, the job builds it again at its next run: take the repository out of `envBuilder.repositories`, or fix the branch, first.

**Old snapshots stay,** with their own tags, because a repeat of a run needs its snapshot. Nothing deletes them by itself yet: in kind they stay until `make kind-down`, and a real registry grows by one snapshot for each change of a default branch, a toolchain or the agent. The layers of the toolchain and the agent are shared. How long they stay there is to be decided with the first real registry ([environments.md](../../docs/environments.md#to-decide-before-staging)); `run_manifests` says which runs a deletion would affect.

## Use it

```go
snapshot, err := environment.Images{Host: host}.Latest(ctx, "market-radar")  // or Registry; or Open(ctx, image)

// A gate: a new sandbox with the files of a commit, as a tar such as git archive makes.
e, err := environment.Start(ctx, provider, id, snapshot, files, lifetime, mayPull)
defer e.Close(ctx)
result, err := e.Run(ctx, "make build")             // ExitCode, Duration, the end of the output
result, outcomes, err := e.Test(ctx, spec.Tests[0]) // and the outcome of each test

// An agent: the caller changes the sandbox first.
spec := snapshot.Sandbox(lifetime, mayPull)
err = provider.Create(ctx, id, spec)
err = environment.Prepare(ctx, provider, id, snapshot)
```

- **An error means that the sandbox failed,** a result with an exit code that the command did. Output and outcomes come from untrusted code (threat T18).
- **`Put` unpacks more files over the checkout,** such as tests that must be those of the trusted commit.
- **`Install` is needed only when a change adds a package.** Without the right to pull it then fails.
- **Keep the variables of `Sandbox`,** also those about the mirror: without them uv does not find what it has in its cache. The [providers of the languages](../../docs/languages.md) set the caches, and keep the tools from the network when nothing may be fetched.
- **`Latest` ignores snapshots of older commits,** such as for an evaluation. Open those by their image.
- **The checkout belongs in `/workspace/repo`.** After `Prepare` it already has the dependencies, so use `git init` and `fetch` there instead of `git clone`. With `git clean -ffd` they stay only if `.gitignore` names them, so the directories under `keep` must be there.
- **`Prepare` can be called again;** it then changes nothing.
- **`env-builder build` and `report` need Docker itself,** to build images. So they cannot run in a worker that reaches Docker through a proxy without that right. Their sandboxes have a namespace of their own (`SANDBOX_NAMESPACE`, by default `env-builder`). `publish` needs no Docker, and builds in a cluster.
- **The image of a service must be in the Docker of the sandboxes** under the checksum of the environment, because nothing fetches it for a run. On the pilot, `pilot ship` brings it. In a local stack, `docker pull <image>` does, or a build of the snapshot. In a cluster the nodes fetch it.
- **Every file in a sandbox is in memory.** A run needs up to the sum of `memory_mb`, `disk_mb` and 1 GB for `/tmp`, and as much as its services.
- **A worker that imports this package** needs `definitions/`, `images/` and `deploy/package-mirror/` in `deploy/Dockerfile` and its `.dockerignore`.

## Add a repository

Copy a [specification](../../definitions/environments/market-radar.yaml) and change it. The fields are explained in [specification.go](specification.go); a field that does not exist is an error. Then make the report and commit both. `make test` fails when one of them is missing.

- **The file is in tada and not in the repository,** because a run could change it there.
- **Toolchains are chosen from [those that tada has reviewed](../../images/README.md#toolchains),** by name and version. Write the version in quotes. A new version is a new file there.
- **A system library or a program that the tests need goes under `libraries`,** as the name of a package of Debian 13, such as `libfontconfig1` or `openssh-client`. The image has little by itself: a test that misses `ssh`, `python3` or `wget` needs its package here. It is installed when the image is built. Nobody can install one in a run.
- **No secrets** in `env`: the code can read them.
- **Only public repositories on GitHub work today.** A private one needs a credential for the clone.
- **Tests must write JUnit or a format of a [provider](../../docs/languages.md),** such as Go's JSON or TRX of .NET, to `$RESULTS`. So each test is known by name.
- **`$RESULTS` can be a file or a directory.** Nothing is there before the command. A tool that writes a report for each part, such as `dotnet test`, Maven or Gradle, makes a directory. In it and below, every file with the ending of the format is a report (`.xml`, `.json`, `.trx`). All must be complete and have a test: **one broken or empty report fails the command**, and so does a directory without any. A test that is in two reports keeps the worse result. Links do not count.

### What GitHub checks and tada does not

A change that is green in tada can still fail a check that GitHub demands before a merge. No program can compare such a check with the commands of the environment, so a person writes down the difference:

```yaml
required_checks:
  build: [] # tada does the same
  test (ubuntu): [The minimum of coverage, The tests on Windows]
```

- **The names are those on GitHub,** which the report asks for: `gh api repos/<owner>/<name>/branches/main --jq .protection` for a branch protection, and `gh api repos/<owner>/<name>/rules/branches/main` for rulesets.
- **Read the workflow of each check,** and write one line for each thing that no command does. An empty list says that nothing is missing.
- **A check that is not named counts as not covered,** and the report says so in bold. `make test` compares the names with [definitions/products](../../definitions/products/).
- **It is shown and stops nothing:** in the report, on the page of a change, in `tada review` and in the pull request.

### The date

`date` says what the clock shows, because old versions of market-radar pass only on their own date:

| Value | The clock shows |
| --- | --- |
| `real` | The real time |
| `commit` | Noon on the day of the commit of the snapshot, and goes on from there |
| `2026-12-18` | The same for a fixed day |

It is the library `libfaketime`, which shifts the answers of the C library. **It does not work for Go,** which does not ask the C library, and in Node not for the times of files.

`Run` and `Test` set it. An agent gets it only if the caller adds the variables from `Snapshot.Clock`.

### Which files are tests

`test_files` names the tests and what only they use, such as `testdata`, with patterns as in [protected-paths](../../definitions/protected-paths/common.txt). The [gates](../gates/README.md) run the tests of `main` on new code, and new tests on the code of `main`. **A helper that is missing in the list counts as code,** and then a change to it can make an old test pass.

## The readiness report

| Verdict | Meaning |
| --- | --- |
| **ready** | Everything passes in every round. With one round, flaky tests are not known |
| **ready, with known failures** | It builds, but the named tests fail or are flaky, or a linter finds something. A gate must not blame a change for them |
| **not ready** | It does not build, or no test passes |
| **blocked** | CI can reach a secret, or the git history has one. No run may start |

- Each round is a new sandbox without package sources. That shows that the snapshot is complete.
- `rounds` in the specification says how many. Two or more are needed to see flaky tests.
- **The tests of market-radar are heavy, up to 15 minutes for one round, so they run once.** Do not raise its `rounds` or repeat its report; the fixtures are there to test tada itself.
- `TADA_ROUND` has the number of the round. The fixtures use it for their seeded flaky test.
- **Secrets of CI** are those that a workflow names, and those that GitHub lists for the repository, its organisation and its environments. Only names are read. Without an answer from GitHub there is no report. `id-token: write` counts as a secret, because other services accept it as a login. **A workflow that no branch and no pull request of tada can start does not block,** such as one that only a push to `main` starts. The report names what it has. A secret that GitHub lists always blocks.
- **Secrets in the history** are found by gitleaks. Exceptions that the repository makes for itself do not count.
- **The owner of tada can accept a finding that is no secret,** such as a made-up key in a test, under `harmless` in the specification. It needs the rule, the file, the line, the whole commit and why, so it covers nothing else. The report still lists it. **Only the owner decides this.** A real secret stays blocked: change it, and take it out of the history.
- **What tada can check** is said for each language that the files are in, with the [levels of its provider](../../docs/languages.md#capabilities) and what a lower one means for the work. It counts the names of files. The verdict and the gates do not depend on it. A report from before 2027 does not have this part until it is made again.
- **Required checks** are those that GitHub demands on the default branch, by a branch protection or a ruleset, with [what of them tada does not do](#what-github-checks-and-tada-does-not). They do not change the verdict.
- Not covered: secrets on runners of one's own, and those for Dependabot and Codespaces.

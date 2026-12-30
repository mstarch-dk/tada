# images/

Container images for the sandboxes of tada (Think, Architect, Develop, Assure).

## The agent

| Image | What it is |
| --- | --- |
| [`agent`](agent/Dockerfile) | The agent, in `/opt/tada`: `agent-runner`, the server of OpenHands and `tmux` for its terminal. On top of the Go toolchain, so that it also runs by itself |

**How an environment gets the agent:** the image of a repository has its toolchains, `git` and `bash`, and copies the directory:

```dockerfile
COPY --from=<the agent image> /opt/tada /opt/tada
```

It needs glibc, so Alpine does not work. Its programs run as a normal user on a read-only root file system.

**OpenHands comes unchanged** from the published image, which is pinned by digest. The rest of that image stays out: a browser, Docker, an editor, and the command-line tools of other vendors. `make agentrun-test` checks this. `tmux` brings its own libraries, so that it works in any image.

## Toolchains

The languages, package managers and linters for the [environments](../internal/environment/README.md) of repositories. An environment names one or more parts with their versions, and `env-builder` makes one image from them ([ADR-0022](../docs/adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md)):

```yaml
toolchains: {go: "1.27", node: "26"}
libraries: [libfontconfig1] # packages of Debian that only this repository needs
```

| Part in [toolchains/](toolchains) | Has |
| --- | --- |
| [`base`](toolchains/base.Dockerfile), always there | Debian 13 with git, bash, curl, make, tini, gitleaks, libfaketime for a fixed date, and the user 10001 |
| [`go-1.27`](toolchains/go-1.27.Dockerfile) | Go, golangci-lint, a C compiler |
| [`node-22`](toolchains/node-22.Dockerfile), [`node-26`](toolchains/node-26.Dockerfile) | Node with npm and pnpm |
| [`python-3.14`](toolchains/python-3.14.Dockerfile) | Python with uv |
| [`dotnet-10.0`](toolchains/dotnet-10.0.Dockerfile) | The SDK of .NET, with ICU |

**How the image is made:** the base with all packages of Debian, then the parts in the order of their names. The parts are in the binary, and the build has no context. To see the image of an environment:

```bash
go run ./cmd/env-builder toolchain market-radar   # builds it and prints its name
```

- **Packages of Debian come from its archive of the day of the base image,** which the digest fixes. So the same parts always give the same versions. **Fixes come only with a newer base image,** which `make updates` proposes. The build needs `snapshot.debian.org`.
- **No packages of a language belong here,** such as those of npm. They are in the snapshot of a repository.

### Add a version or a part

1. Write `toolchains/<name>-<version>.Dockerfile`, with only what it adds to the base: no `FROM` and no `USER`. The name has the version that an environment writes, such as `26` or `1.27`, and the file the exact one.
2. Copy from the image of the publisher, pinned by tag and digest. It must be made for glibc, so not for Alpine.
3. Name the packages of Debian that it needs in a line `# packages: a b`. Look for missing ones with `ldd`.
4. If another version of the same image stays, add its name to `sideBySide` in [dev/supplychain/images.go](../dev/supplychain/images.go).
5. Run `go test ./internal/environment ./dev/supplychain`, then `make environment-test`, which also starts an agent in Go with Node and in .NET with Node.

**After an update to another version,** such as Go 1.28, the file needs another name, and the environments the new version. A test fails until then. Remove a version when no environment names it: old snapshots still work.

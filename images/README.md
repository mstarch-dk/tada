# images/

Container images for the sandboxes of tada (Think, Architect, Develop, Assure).

## The agent

| Image | What it is |
| --- | --- |
| [`agent`](agent/Dockerfile) | The agent, in `/opt/tada`: `agent-runner`, the server of OpenHands and `tmux` for its terminal. On top of the Go toolchain, so that it also runs by itself |

**How an environment gets the agent:** the image of a repository has the toolchain, `git` and `bash`, and copies the directory:

```dockerfile
COPY --from=<the agent image> /opt/tada /opt/tada
```

It needs glibc, so Alpine does not work. Its programs run as a normal user on a read-only root file system.

**OpenHands comes unchanged** from the published image, which is pinned by digest. The rest of that image stays out: a browser, Docker, an editor, and the command-line tools of other vendors. `make agentrun-test` checks this. `tmux` brings its own libraries, so that it works in any image.

## Toolchains

The toolchains for the [environments](../internal/environment/README.md) of repositories: languages, package managers and linters. `env-builder` builds them from the Dockerfiles in its binary, without a build context.

| Image | Has |
| --- | --- |
| `go` | Go, golangci-lint, gitleaks |
| `python-node` | Python 3.14 with uv, Node 22 with npm and pnpm, libfaketime for a fixed date, gitleaks |

- An image needs glibc, bash, git, tini and the user 10001, also for the agent.
- **No dependencies of a repository belong here.** Those are in its snapshot.
- Versions without a digest, such as pnpm and Python, are exact, and `make updates` does not know them. uv checks the download of Python, npm that of pnpm.
- Packages of Debian, such as `libfaketime`, come at the version of the day. The ID of a snapshot fixes what was used.

# images/

The toolchains for the [environments](../internal/environment/README.md) of repositories: languages, package managers and linters. `env-builder` builds them from the Dockerfiles in its binary, without a build context.

| Image | Has |
| --- | --- |
| `go` | Go, golangci-lint |
| `python-node` | Python 3.14 with uv, Node 22 with npm and pnpm, libfaketime for a fixed date |

- An image needs glibc, bash, git, tini and the user 10001, also for the agent.
- **No dependencies of a repository belong here.** Those are in its snapshot.
- Versions without a digest, such as pnpm and Python, are exact, and `make updates` does not know them. uv checks the download of Python, npm that of pnpm.
- Packages of Debian, such as `libfaketime`, come at the version of the day. The ID of a snapshot fixes what was used.

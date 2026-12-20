# internal/sandbox

Gives each run of tada (Think, Architect, Develop, Assure) a place of its own, where hostile code can do no harm. The decisions are in [ADR-0005](../../docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md), the threats in [T06 and T10](../../docs/threat-model.md#t06-sandbox-escape).

| Package | Job |
| --- | --- |
| `sandbox` | The interface `Provider`, what a sandbox can ask for, and `Sweep`, which cleans up |
| `sandbox/docker` | The provider for Docker, on this machine or over SSH |
| `sandbox/sandboxtest` | The contract test that every provider must pass. It names nothing of Docker, so the provider for Kubernetes (TASK-12.6) runs it too |

[internal/agentrun](../agentrun/README.md) uses it for agents. `orchestrator-worker` calls `Sweep` every minute, and reaches Docker through [`docker-proxy`](../dockerproxy/README.md).

## How the Docker provider isolates

Each sandbox has an isolated network of its own. A second container in it, the [forwarder](../forwarder/forwarder.go), passes connections to fixed addresses.

| Must not happen | What prevents it |
| --- | --- |
| A sandbox reaches the internet, the metadata address, the host or another run | Its network has no route out, no IPv6, and no address of the host in IPv4 |
| A run chooses another destination | A run names services; their addresses are in the configuration of the provider |
| A run pulls packages without the right | `PullPackages` is off by default, and `package-mirror` is refused as a normal service |
| Data leaves through DNS | No name server. The permitted names are in `/etc/hosts` |
| A run starts without gVisor | There is no default runtime. With `RequireGVisor`, the provider asks the kernel of the runtime and does not trust its name |
| Code gets more rights | Not root, no capabilities, read-only root file system, no mounts of the host |
| One run uses up the machine | Limits on CPU, memory, processes and every writable directory. The log has a limit too |
| An image brings an unlimited directory | An image that declares a volume is refused, unless the volume is a writable directory with a size |
| A sandbox is used twice | `Create` with an id that exists fails, also when that sandbox has ended |
| Something is left after a crash | `Sweep`, see below |

## What a caller must know

- **Files count as memory.** Writable directories are kept in memory, because that is the only limit on disk space that works on every file system of the host. The limit on memory is raised by their sizes, so one run can use `Memory` plus all `Writable`. Plan the server for that sum.
- **Writable directories start empty** and hide what the image has there.
- **The agent needs room in `/tmp`:** OpenHands 1.73.1 unpacks 320 MB there when it starts. With that, it runs with a read-only root file system, under runc and gVisor.
- **At the limit on processes or memory, gVisor ends the whole sandbox.** `State` then says why, and the files are lost. With runc, only the process that asks for more fails.
- **A host that is out of inotify instances hides the limit on memory.** The limit still holds, but Docker does not notice it, so `State` says "exited" instead of "out of memory". The log of containerd then has `failed to watch oom events ... too many open files`. Every container uses an instance, and the default of 128 per user is little for a machine with a kind cluster: raise `fs.inotify.max_user_instances`.
- **`Sweep` is the only clean-up after a crash.** The worker calls it when it starts and every minute, with the runs that are active. Until then, a sandbox that was left behind keeps using CPU, but its forwarder ends with its lifetime, and with it every way out.
- **Two environments on one daemon need different namespaces,** or one removes the sandboxes of the other.
- **What comes out of `Exec` is untrusted** and can be endless. Give it a writer with a limit.
- **The `docker` command must be installed** where the worker runs, and `ssh` for another machine. The image of tada's services has neither yet.

## Sidecars

A sandbox can have services of its own, such as a database for the tests of a repository. They run in its network, with the same runtime and settings, and each with its own limits. The test uses a real Postgres.

## Over SSH

`Host: "ssh://user@address"` is all that changes. Let `ssh` share one connection, or each call makes a new one:

```
ControlMaster auto
ControlPath ~/.ssh/%C
ControlPersist 10m
```

Measured on 2026-12-20 in WSL2, with another Docker daemon in a container on the same machine. So the delay of a real network is missing:

| | Create, with forwarder | `Exec`, median of 30 |
| --- | --- | --- |
| This machine | 1.5 s | 76 ms |
| SSH, shared connection | 1.6 s | 180 ms |
| SSH, a new connection each time | 3.0 s | 432 ms |

## Tests

```bash
make sandbox-test                        # about 3 minutes
SANDBOX_RUNTIME=runsc make sandbox-test  # with gVisor
SSH=1 make sandbox-test                  # with another Docker daemon, over SSH
SANDBOX_PROXY=1 make sandbox-test        # through docker-proxy, as in the local stack
```

They use containers of their own and do not touch the local stack. `make dev-e2e` repeats the part about the network with the real services of compose. What they do not prove is in [dev-parity.md](../../docs/dev-parity.md).

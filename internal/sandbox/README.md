# internal/sandbox

Gives each run of tada (Think, Architect, Develop, Assure) a place of its own, where hostile code can do no harm. The decisions are in [ADR-0005](../../docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md), the threats in [T06 and T10](../../docs/threat-model.md#t06-sandbox-escape).

| Package | Job |
| --- | --- |
| `sandbox` | The interface `Provider`, what a sandbox can ask for, and `Sweep`, which cleans up |
| `sandbox/docker` | The provider for Docker, on this machine or over SSH |
| `sandbox/kubernetes` | The provider for a cluster: one pod per sandbox. The pilot does not use it |
| `sandbox/sandboxtest` | The contract test that every provider must pass. It names nothing of Docker or Kubernetes |

[internal/agentrun](../agentrun/README.md) uses it for agents. `orchestrator-worker` calls `Sweep` every 15 seconds. `SANDBOX_PROVIDER` chooses its provider: `docker`, through [`docker-proxy`](../dockerproxy/README.md), or `kubernetes`.

## How the Docker provider isolates

Each sandbox has an isolated network of its own. A second container in it, the [forwarder](../forwarder/forwarder.go), passes connections to fixed addresses.

| Must not happen | What prevents it |
| --- | --- |
| A sandbox reaches the internet, the metadata address, the host or another run | Its network has no route out, no IPv6, and no address of the host in IPv4 |
| A run chooses another destination | A run names services; their addresses are in the configuration of the provider |
| A run pulls packages without the right | `PullPackages` is off by default, and `package-mirror` is refused as a normal service |
| Data leaves through DNS | No name server. The permitted names are in `/etc/hosts` |
| A run starts without gVisor | There is no default runtime. With `RequireGVisor`, the provider asks the kernel of the runtime and does not trust its name |
| A sandbox starts on a pilot server that has changed since [its proof](../dockerproxy/README.md#the-proof-of-the-server) | `docker-proxy` refuses it, and the provider returns `ErrUnproven`. `Ready` asks before a run begins |
| Code gets more rights | Not root, no capabilities, read-only root file system, no mounts of the host |
| One run uses up the machine | Limits on CPU, memory, processes and every writable directory. The log has a limit too |
| An image brings an unlimited directory | An image that declares a volume is refused, unless the volume is a writable directory with a size |
| A sandbox is used twice | `Create` with an id that exists fails, also when that sandbox has ended |
| Something is left after a crash | `Sweep`, see below |

## How the Kubernetes provider isolates

A sandbox is one pod, in a namespace that holds nothing else. The chart [tada-sandboxes](../../deploy/helm/tada-sandboxes/values.yaml) makes the namespace and everything that keeps a pod in. The worker can only create, read and delete pods there, and run commands in them. It has no right in the namespaces of tada's own services.

| Must not happen | What prevents it |
| --- | --- |
| A sandbox reaches the internet, DNS, the metadata address, a node, the Kubernetes API or another run | A network policy that denies everything in both directions, enforced by Cilium |
| A run chooses another destination | One policy for each permitted service, in the chart. A run only gets its label. The worker looks up the address and writes it to `/etc/hosts` |
| A worker that was taken over starts a pod that isolates nothing | The API refuses it: the Pod Security level `restricted`, and an admission policy for the runtime, the limits, the volumes, the variables and the user namespace |
| A run starts without gVisor | There is no default runtime class. With `RequireGVisor`, each pod looks at its kernel before anything else runs; `make kind-gvisor-test` shows it on a node whose `runsc` is runc |
| A sandbox reads the login with which its image was pulled | `PullSecret` names it for the kubelet only. No container gets it, the API refuses a pod with a Secret as a file or a variable, and no policy opens the registry |
| Code gets more rights | As with Docker, and also a user namespace of its own. No token for the API |
| One run uses up the machine | Limits on CPU, memory and every writable directory in the pod spec. The limit on processes comes from `sandbox-launcher` |
| Something is left after a crash | One object for each sandbox, so nothing is left in part. `Sweep`, and Kubernetes itself ends a pod after its lifetime |

**`sandbox-launcher`** does what a pod spec cannot say. An init container puts it into the pod. It sets the limit on processes, gives each writable directory to its user, refuses volumes that an image declares, and checks that the node applies the size limits. It runs before the command of the sandbox, with the same rights.

What differs from Docker, for the same contract:

- **Sidecars share the network of the sandbox.** They answer on `127.0.0.1`, so two of them cannot use the same port, and they reach the same services as the sandbox.
- **No forwarder.** A service has the port that it has in the cluster: `model-gateway` is on 8080 and not on 8081. So the worker takes the ports from the configuration of its provider.
- **The limit on processes counts those of one user in the pod.** A sidecar with the same user counts too.
- **At the limit on processes, only the process that asks for more fails.** So `State` never says "too many processes".
- **The log of a sandbox and `/dev/termination-log` are on the disk of the node.** The kubelet ends a pod that logs more than 64 MB, but looks only every few seconds. The other file can grow to the size of the largest writable directory.
- **A pod can wait for a node.** `Create` gives up after 5 minutes.

### Under gVisor in a pod

`make kind-gvisor-test` showed this on 2026-12-21, with gVisor 20261214.0 in a kind node; [dev-parity.md](../../docs/dev-parity.md#gvisor) says what is still open.

| Limit | What happens when it is reached |
| --- | --- |
| **Processes** | Only the process that asks for more fails: a shell says it cannot fork. The sandbox goes on, also after a fork bomb, and so do its neighbours. gVisor counts `RLIMIT_NPROC` itself, for all containers of the pod with the same user |
| **Memory** | The command that asks for more ends (with code 128 in the test), and the sandbox goes on. `State` therefore never says "out of memory" here. Only the sum for the whole pod holds, see below |
| **CPU** | The pod gets the sum of its containers. The command is slower and ends |
| **A writable directory** | It is full: "No space left on device". The sandbox goes on and works again after cleaning up. gVisor shows the size, so `sandbox-launcher` checks it as with runc |
| **`/tmp`, when the spec has no directory there** | gVisor makes it itself, in the memory of the sandbox, with half of the limit on memory of the pod. Full, it says "No space left on device", as above. `sandbox-launcher -gvisor` accepts exactly this mount and no other; a volume of an image is 9p under gVisor and is still refused |
| **One file** | `RLIMIT_FSIZE` holds: "File size limit exceeded", also for `/dev/termination-log` |

What else differs from runc:

- **The containers of a pod share one gVisor.** Its cgroup is that of the pod, and the cgroups of the containers stay empty. So only the sum of the limits holds, and a sidecar can use the memory or CPU that its sandbox does not use. An init container counts with its own limits, so `prepare` asks for no more CPU than its container.
- **Swap.** Kubernetes forbids it for each container, but not for the pod. On a node with swap, a sandbox at its limit on memory would swap instead of failing. A node for sandboxes must have no swap.
- **No user namespace:** `hostUsers` is true, because gVisor keeps the users apart. The admission policy of the chart allows that only with the handler `runsc`.
- **Cilium needs `socketLB.hostNamespaceOnly: true`.** gVisor has a network stack of its own, so Cilium's load balancing at the socket never sees a connection to a Service. Without it, no permitted service answers. The policies hold either way.
- **A node whose `runsc` is not gVisor** starts no command: the init container ends with "gVisor is required, but this is another kernel", the pod fails, and `Exec` returns an error.

## What a caller must know

- **Files count as memory.** Writable directories are kept in memory, because that is the only limit on disk space that works on every file system of the host. The limit on memory is raised by their sizes, so one run can use `Memory` plus all `Writable`. The provider counts that sum, see [below](#room-on-the-server).
- **Writable directories start empty** and hide what the image has there.
- **The agent needs room in `/tmp`:** OpenHands 1.73.1 unpacks 320 MB there when it starts. With that, it runs with a read-only root file system, under runc and gVisor.
- **With Docker, at the limit on processes or memory, gVisor ends the whole sandbox.** `State` then says why, and the files are lost. With runc, and with gVisor in a pod, only the process that asks for more fails.
- **A host that is out of inotify instances hides the limit on memory.** The limit still holds, but Docker does not notice it, so `State` says "exited" instead of "out of memory". The log of containerd then has `failed to watch oom events ... too many open files`. Every container uses an instance, and the default of 128 per user is little for a machine with a kind cluster: raise `fs.inotify.max_user_instances`.
- **`Sweep` is the only clean-up after a crash.** The worker calls it when it starts and every 15 seconds, with the runs that are active. Until then, a sandbox that was left behind keeps using CPU, but its forwarder ends with its lifetime, and with it every way out.
- **Two environments on one daemon or cluster need different namespaces,** or one removes the sandboxes of the other.
- **What comes out of `Exec` is untrusted** and can be endless. Give it a writer with a limit.
- **The `docker` command must be installed** where the worker runs, and `ssh` for another machine. The image of tada's services has neither yet.

## Room on the server

With Docker, `Create` adds up what all sandboxes of its namespace may use: memory, files, sidecars and forwarder. It makes a new one only when that fits into the memory of the server, less 1 GiB for its system. Each network has the sum of its sandbox in a label. In a cluster, Kubernetes does this itself.

| | |
| --- | --- |
| **It does not fit now** | `Create` waits, for at most an hour, and then returns `ErrNoRoom`. The worker logs "a sandbox waits for memory" |
| **It can never fit** | `ErrTooLarge` at once. The run goes to a person, with the numbers |
| **What it does not see** | Sandboxes of another namespace, such as those of `env-builder`, and other programs. Two workers that start sandboxes at the same moment |

When a sandbox ran out of memory, `State` says whether at its own limit (`OwnMemory`) or because the server had none left (`ServerMemory`). It needs a server that [records it](../dockerproxy/README.md#whose-memory-was-used-up); elsewhere it says only `OutOfMemory`.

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
make kind-sandbox-test                   # the provider for Kubernetes, about 6 minutes; needs the cluster
make kind-gvisor-test                    # the same under gVisor, and OpenHands, in a cluster of its own; about 15 minutes
make sandbox-test                        # about 3 minutes
SANDBOX_RUNTIME=runsc make sandbox-test  # with gVisor
SSH=1 make sandbox-test                  # with another Docker daemon, over SSH
SANDBOX_PROXY=1 make sandbox-test        # through docker-proxy, as in the local stack
```

They use containers, or namespaces, of their own and do not touch the local stack. `make dev-e2e` and `make kind-e2e` repeat the part about the network with the real services. What they do not prove is in [dev-parity.md](../../docs/dev-parity.md).

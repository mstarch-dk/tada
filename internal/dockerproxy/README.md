# internal/dockerproxy

Stands between `orchestrator-worker` and a Docker daemon in tada (Think, Architect, Develop, Assure). Whoever may create any container owns the machine. So the worker, which reads the output of agents, does not get the Docker socket (threat [T06](../../docs/threat-model.md#t06-sandbox-escape)).

```text
orchestrator-worker --(socket in a volume)--> docker-proxy --(/var/run/docker.sock)--> Docker
```

`cmd/docker-proxy` is the only container with the socket. It has no network, no capabilities and a read-only file system.

## What it allows

| Request | Condition |
| --- | --- |
| Create a container | A sandbox, or its forwarder: no root, no capabilities, `no-new-privileges`, read-only root, all limits, the configured runtime, and only the isolated network of its own sandbox |
| A container in the network of the services | Only `forwarder` from tada's own image, with the configured targets |
| Create a network | Internal and isolated, with the name that fits its labels |
| Inspect, start, remove, run a command | Only for containers and networks with the label of its namespace. Others look as if they did not exist. A command runs as the user of the sandbox, never privileged |
| List | Only with a filter for the namespace |
| Look at an image | Only a snapshot, or one that is named with its checksum, such as that of a service |
| Everything else, such as fetching images, builds, volumes, logs and files | Refused |

**The body of a request is written again** from the settings that the proxy knows. An unknown setting with a value is refused, and one without a value is dropped. So a new option of Docker is refused until somebody allows it here.

It repeats the rules of [`sandbox/docker`](../sandbox/docker/docker.go) on purpose, and each side has its own copy of the configuration.

**The container without a label** is the worker's look at the kernel when it starts: `forwarder -kernel` from tada's own image, without a network. Nothing else may run that way.

## The proof of the server

With `DOCKER_PROXY_PROOF`, which only the pilot sets, it makes no sandbox until the server has passed [the proof](../../deploy/pilot/proof.sh) of ADR-0005. This holds for every repository, because tada cannot tell a real one from a test. The code is in [proof.go](proof.go).

| | |
| --- | --- |
| **What must fit** | The record says that it passed, and the kernel, `firewall.nft`, `daemon.json` and `images.env` are the same as then. Everything is read again at each request |
| **What deletes the record** | `pilot setup`, `pilot deploy`, the start of a new proof, and a way to the internet, which the server looks for every 30 seconds. A restart keeps it |
| **What is refused** | New networks and containers. Listing, removing, and the look at the kernel still work, so the worker can start and clean up |
| **What the worker does** | It asks at the start of a run, with a list of networks named `tada.proof`. A run that may not have a sandbox goes to a person at once |

It does not see changes by hand on the platform server or in Hetzner's Cloud Firewall, rules that somebody loads without changing `firewall.nft`, or what a person starts with Docker itself, such as `env-builder`.

## Whose memory was used up

Docker says only that a container ran out of memory, and not whether at its own limit or because the server had none left. The kernel says it in its log. On the pilot, [memory-log.sh](../../deploy/pilot/sandbox/memory-log.sh) writes one line for each container from it, and `DOCKER_PROXY_MEMORY_LOG` is the path of that file. The worker asks with a list of networks named `tada.memory.<id of the container>`. Without the file, as in the local stack, the list is empty, and the run says that it does not know.

## What it does not do

- **It does not judge what runs in a sandbox.** Whoever controls the worker can start any local image as a sandbox, read what runs in the sandboxes of its namespace, and stop them.
- **It does not limit how many sandboxes there are,** or how large they are. The [provider](../sandbox/README.md#room-on-the-server) of the worker does.
- **It fetches no images.** They must be on the machine already. The worker asks for those of services before a run begins, and `pilot ship` brings them ([how](../../docs/admin/repositories.md#7-bring-the-environment-to-the-servers)).

## Configuration

`docker-proxy` and the worker read the same variables; see `FromEnv` in [`sandbox/docker`](../sandbox/docker/env.go) and `x-sandbox-env` in [compose](../../dev/compose/compose.yaml). The proxy also reads `DOCKER_SOCKET`, `DOCKER_PROXY_SOCKET`, `DOCKER_PROXY_PROOF`, the path of the record, and `DOCKER_PROXY_MEMORY_LOG`. gVisor is required unless `SANDBOX_ALLOW_WITHOUT_GVISOR` is `true`, as it is locally.

## Tests

`go test ./internal/dockerproxy` tries every setting that must be refused. `SANDBOX_PROXY=1 make sandbox-test` runs the whole contract of the sandboxes through the proxy, and asks it for forbidden things with the real `docker` command. `make pilot-test` shows the refusal before the proof on a server.

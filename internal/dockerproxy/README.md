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
| Everything else, such as images, builds, volumes, logs and files | Refused |

**The body of a request is written again** from the settings that the proxy knows. An unknown setting with a value is refused, and one without a value is dropped. So a new option of Docker is refused until somebody allows it here.

It repeats the rules of [`sandbox/docker`](../sandbox/docker/docker.go) on purpose, and each side has its own copy of the configuration.

## What it does not do

- **It does not judge what runs in a sandbox.** Whoever controls the worker can start any local image as a sandbox, read what runs in the sandboxes of its namespace, and stop them.
- **It does not limit how many sandboxes there are,** or how large they are.
- **It pulls no images.** They must be on the machine already.

## Configuration

`docker-proxy` and the worker read the same variables; see `FromEnv` in [`sandbox/docker`](../sandbox/docker/env.go) and `x-sandbox-env` in [compose](../../dev/compose/compose.yaml). The proxy also reads `DOCKER_SOCKET` and `DOCKER_PROXY_SOCKET`. gVisor is required unless `SANDBOX_ALLOW_WITHOUT_GVISOR` is `true`, as it is locally.

## Tests

`go test ./internal/dockerproxy` tries every setting that must be refused. `SANDBOX_PROXY=1 make sandbox-test` runs the whole contract of the sandboxes through the proxy, and asks it for forbidden things with the real `docker` command.

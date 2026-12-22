# Update the servers of the pilot

For tada (Think, Architect, Develop, Assure): how the operator updates both servers. Once a week, after the [weekly round](../supply-chain.md#the-weekly-round), and at once when the scan finds something that is known to be exploited. It takes 10 to 30 minutes, and runs must wait.

All commands need `export PILOT_DIR=~/tada-pilot`.

## Before

- [ ] The change is merged, and `make check` passed.
- [ ] **No run is active.** This must print nothing:

```bash
deploy/pilot/pilot ssh sandbox "docker ps --filter label=tada.sandbox.id --format '{{.Names}}'"
```

- [ ] There is a fresh backup. This makes one now; the services stop for a minute or so:

```bash
deploy/pilot/pilot ssh platform systemctl start tada-backup.service
```

- [ ] **The new version has all its secrets.** `deploy` stops with `secrets.sops.yaml has no …` when one is missing, and the old version runs on. Make a password like this, and nobody sees it:

```bash
source dev/bind-tools.sh && openssl rand -hex 24 | sed 's/.*/"&"/' | SOPS_AGE_KEY_FILE=$PILOT_DIR/operator.age.key sops set --value-stdin $PILOT_DIR/secrets.sops.yaml '["minio"]["api"]'
```

Then bring it to the server; `deploy` does not do that. The version that runs now ignores it:

```bash
deploy/pilot/pilot secrets
```

| Since | New secret |
| --- | --- |
| 2026-12-21 | `minio/api`: `api` reads what an approver sees of a change |
| 2026-12-22 | `protection/github_token` and `protection/forgejo_token`, for the check of the protected paths: [change-pilot-secrets.md](change-pilot-secrets.md#the-tokens-of-the-check). `deploy` does not stop without them; the check fails and `ProtectionUnknown` fires. `pilot forgejo-tokens` makes the second one, and new tokens for the other two |

## 1. Open the sandbox server

Set `sandbox_maintenance = true` in `terraform.tfvars` and run `apply`, as in [set-up-pilot.md](set-up-pilot.md#3-look-at-the-plan). After two hours an alert reminds you to close it again.

**From here on no sandbox starts,** until the proof has passed at the end. A run that somebody starts meanwhile ends at once with a message.

## 2. Debian, both servers

First the sandbox server. When it works, the platform server:

```bash
deploy/pilot/pilot ssh sandbox "apt-get update -q && apt-get dist-upgrade -y && reboot"
```

```bash
deploy/pilot/pilot ssh platform "apt-get update -q && apt-get dist-upgrade -y && reboot"
```

The services start by themselves. Docker and containerd do not change here, because their versions are held.

## 3. Docker, gVisor, SOPS

When [versions.env](../../deploy/pilot/common/versions.env) changed, which happens by hand and in a pull request:

```bash
deploy/pilot/pilot setup
```

| What | Where to find the version and checksum |
| --- | --- |
| Docker, containerd, compose | [The packages for Debian 13](https://download.docker.com/linux/debian/dists/trixie/pool/stable/amd64/). At least 7 days old. Debian checks them with Docker's key |
| gVisor | [Releases](https://github.com/google/gvisor/releases), and `gvisor.tar.bz2.sha512` next to the file |
| SOPS | [Releases](https://github.com/getsops/sops/releases), and the list of checksums there. Keep equal to `tools.mk` |

## 4. tada and the adopted images

```bash
deploy/pilot/pilot deploy
```

If it stops because of a missing secret, add the secret and run `pilot secrets`, which starts the new version too. Do not run `deploy` a second time for that: it would write over the names of the old images, which are the way back.

Keep the list of contents with it: `make sbom`, and copy `sbom/` to your private directory, under the commit.

## 5. Close, and check

- [ ] Remove `sandbox_maintenance`, `apply`.
- [ ] `deploy/pilot/pilot proof` passes. It shows also that the sandbox server is closed. Without it no run can work.
- [ ] No alert is firing, and all services are green in Grafana.
- [ ] Write the date and what was updated in your private directory.

## When something is wrong

- **tada does not start:** go back to the images from before. This works only if the new version had no migration of the database; otherwise [restore](restore-pilot.md) the backup of today.

```bash
deploy/pilot/pilot ssh platform "cp /etc/tada/images.env.old /etc/tada/images.env && tada-start"
```

```bash
deploy/pilot/pilot ssh sandbox "cp /etc/tada/images.env.old /etc/tada/images.env && tada-start"
```

- **Docker or gVisor:** put the old version back in `versions.env` and run `setup`.
- **Going back is a change too,** so run `pilot proof` afterwards.
- **A run says that the sandbox server has not passed the proof:** run `pilot proof`, and start the run again. This shows what is missing:

```bash
deploy/pilot/pilot ssh sandbox "cat /etc/tada/proof; journalctl CONTAINER_TAG=docker-proxy --lines 5 --output cat"
```

- **A server does not come back after a reboot:** Hetzner Console → server → Console shows why; the rescue system opens its disk.

## Times

| Date | What | Time |
| --- | --- | --- |
| 2026-12-21 | Both servers: Debian with restarts (34 s and 43 s), and a version of tada with two migrations and a new secret | 10 minutes, of which 5 for the proof |

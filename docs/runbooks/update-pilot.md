# Update the servers of the pilot

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): how the server administrator updates both servers. Once a week, after the [weekly round](../supply-chain.md#the-weekly-round), and at once when the scan finds something that is known to be exploited. It takes 10 to 30 minutes, and runs must wait.

All commands need `export PILOT_DIR=~/tada-pilot`.

## Before

- [ ] The change is merged, and `make check` passed.
- [ ] **No run is active.** This must print nothing:

```bash
deploy/pilot/pilot ssh sandbox "docker ps --filter label=tada.sandbox.id --format '{{.Names}}'"
```

- [ ] **From a version before 2026-12-25:** [finish what waits in `staging/main`](changes-side-by-side.md#go-over-from-stagingmain) first. The new version cannot promote it.
- [ ] **From a version before TASK-46 [Tags on GitHub]:** set the new rule for tags on each product first, or `ProtectionDiffers` fires: `GITHUB_TOKEN=$(gh auth token) go run ./cmd/protection apply-github <product>`, for each file in `definitions/products`. `RulesetChanged` then mails for a day, because the rules did change.
- [ ] **From a version before 2026-12-26:** nothing to prepare for the [prepared row](../architecture/promotion.md#the-prepared-row). It begins by itself after the update, and `tada status` shows it. For its first merge, watch that tada updates the next pull request. On the test repository it worked on 2026-12-26 (`make github-contract-test`).
- [ ] **From a version before part 4 of TASK-30.2 [Pull requests without an approval]:** nothing to prepare, and nothing changes by itself: every change needs an approval as before. To use it, do this after the update, in this order: the rule for tags on the product, then [the permission](../admin/unattended.md#allow-it), then a run in the mode `auto` or `plan`. The way back to the older version works only until the first pull request without an approval.
- [ ] **From a version before the modes of TASK-30.4 [Modes]:** nothing to prepare. Items that are released already get the mode `manual`, so their runs also wait after the plan and at each question. Change the mode on the page of the item if you do not want that. New releases and starts get `auto`, so **in a repository with [the permission](../admin/unattended.md), their changes go to GitHub without an approval.** Set [another default](../admin/unattended.md) right after the update if you do not want that. `tada start` has `--work-mode` instead of `--wait` and `--without-approval`, so everybody needs the new client.
- [ ] **From a version before 2026-12-27:** the new version needs four new passwords for the database and a tunnel between the servers: [roles and the tunnel](#roles-and-the-tunnel-for-the-first-time), in place of steps 3 and 4. The way back needs the backup, because of a migration.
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
| 2026-12-27 | `postgres/tada_api`, `postgres/tada_orchestrator_worker`, `postgres/tada_model_gateway` and `postgres/tada_integrations`: [a role for each service](#roles-and-the-tunnel-for-the-first-time) |
| 2026-12-22 | `github_app/private.pem`, and in `pilot.env` the settings `GITHUB_APP_ID` and `GITHUB_APP_INSTALLATION`, for `integrations`: [below](#integrations-for-the-first-time). `deploy` stops without them, before it changes a server |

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

**Does the image of `minio` change?** Then do [the object storage](#the-object-storage) first.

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

## The object storage

Only when the image of `minio` changes. An older version may not understand what a newer one wrote, so the way back is **the old image with a copy of its volume from before**. The nightly backup is not enough for that: it has no transcripts.

Do this right before `pilot deploy` in step 4. `minio`, `api`, `orchestrator-worker` and `audit-copier` stop for a few seconds.

1. Look whether the storage is in order. The first command must find no difference, and the second must print nothing, because no service of tada makes delete markers:

```bash
deploy/pilot/pilot ssh platform docker exec tada-audit-copier-1 audit-copier verify
```

```bash
deploy/pilot/pilot ssh platform 'docker exec tada-minio-1 mc ls --recursive --versions --json local | jq --compact-output "select(.isDeleteMarker) | {key, versionId, lastModified}"'
```

**If one of them finds something, stop and copy nothing over:** keep the volume as it is, and see [check-audit-log.md](check-audit-log.md).

2. Copy the volume. It refuses when there is a copy already:

```bash
deploy/pilot/pilot ssh platform 'set -e; test ! -e /var/lib/tada/minio-before; docker stop tada-audit-copier-1 tada-api-1 tada-orchestrator-worker-1 tada-minio-1; cp -a "$(docker volume inspect --format "{{.Mountpoint}}" tada_minio-data)" /var/lib/tada/minio-before; docker start tada-minio-1 tada-api-1 tada-orchestrator-worker-1 tada-audit-copier-1'
```

3. Go on with step 4. `deploy` fetches the new image and starts it on the same volume.
4. Run both commands of step 1 again. Then look for the new version, and that the bucket is still locked:

```bash
deploy/pilot/pilot ssh platform 'docker inspect --format "{{.Config.Image}} {{.State.Health.Status}}" tada-minio-1; docker exec tada-minio-1 mc retention info --default local/audit-log'
```

5. **After a week, delete the copy:** it holds transcripts, which must not outlive [their 30 days](../adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md).

```bash
deploy/pilot/pilot ssh platform rm -r /var/lib/tada/minio-before
```

**The way back.** `images.env.old` does not help here, because the image of `minio` is in `compose.yaml`. What was stored since the copy is lost, except the audit log: `audit-copier` copies those entries again from the database.

1. Put the old line with the image back in `deploy/pilot/platform/compose.yaml`, and commit it on a branch.
2. Exchange the volume. The newer data stays in `minio-after`, in case you need it:

```bash
deploy/pilot/pilot ssh platform 'set -e; test -d /var/lib/tada/minio-before; test ! -e /var/lib/tada/minio-after; docker stop tada-audit-copier-1 tada-api-1 tada-orchestrator-worker-1 tada-minio-1; data=$(docker volume inspect --format "{{.Mountpoint}}" tada_minio-data); mv "$data" /var/lib/tada/minio-after; cp -a /var/lib/tada/minio-before "$data"'
```

3. `pilot deploy` from that branch. It starts everything again.
4. `audit-copier verify` finds no difference after about 20 seconds. Then step 5 of this runbook as always.
5. Delete `minio-before` and `minio-after` after a week.

### From `pgsty/minio` to `pgsty/silo`

The same fork of MinIO under its new name (TASK-22 [Object store image]). Settings, users and the volume stay; no secret is new.

**Tried on 2026-12-22,** on the servers of `make pilot-test` with the commands above, forward, back and forward again. 604 copied events, users, rights, object lock and an artifact were the same each time, and after the way back `audit-copier` copied 600 newer events again. Copying the volume stopped the services for 7 s, the start with the new image took 14 to 27 s, and with the old one 25 to 37 s. **Done on the real servers the same day:** `deploy` took 53 s, the copied events were the same before and after, and there was no delete marker.

## `integrations` for the first time

`integrations` opens pull requests on GitHub (TASK-12.20 [Integrations on the pilot]). It brings a service, a rule of the firewall and a timer. **The order matters:** `deploy` before `setup`, because `setup` starts what is in the new `compose.yaml`, and the old images do not have the program. The same `setup` installs the timer of the protected paths (TASK-12.16 [Protected paths]), so one round is enough for both.

1. Put `GITHUB_APP_ID` and `GITHUB_APP_INSTALLATION` in `pilot.env`, and [the key](github-app.md#5-give-it-to-tada) in `secrets.sops.yaml`. For the check of the protected paths, add [its token for GitHub](change-pilot-secrets.md#the-tokens-of-the-check).
2. Do [Before](#before) and [open the sandbox server](#1-open-the-sandbox-server).
3. Make the token of the check for Forgejo. This also brings the settings and all secrets to the server; the version that runs now ignores the new ones:

```bash
deploy/pilot/pilot forgejo-tokens
```

4. The new version. Until the next step, the firewall holds `integrations` back:

```bash
deploy/pilot/pilot deploy
```

5. The rule of the firewall, and the timers:

```bash
deploy/pilot/pilot setup
```

6. Do [Close, and check](#5-close-and-check), with the proof.
7. The first must say `GitHub answers and takes the credential`. The second shows the result of both checks:

```bash
deploy/pilot/pilot ssh platform docker exec tada-integrations-1 integrations check
```

```bash
deploy/pilot/pilot ssh platform 'systemctl start tada-github tada-protection; journalctl --unit tada-github --unit tada-protection --since -5min --no-pager; cat /var/lib/prometheus/node-exporter/tada-github.prom'
```

**Done on the real servers on 2026-12-24:** the internet access of the sandbox server was open for 4 minutes, `deploy` took 62 s, `setup` 44 s, and the proof passed.

**The way back.** `images.env.old` does not help here, because the old images have no `integrations`, and `compose.yaml` wants it. Check out the commit that ran before, and run `pilot deploy`; it removes the container of `integrations`. The key can stay in the file. To stop only the way to GitHub, suspend the app: [github-app.md](github-app.md#if-the-key-was-stolen).

## Roles and the tunnel for the first time

TASK-42 [Database roles and encryption] changes three things at once:

- Each service has its own login in Postgres, and the shared one, `tada_service`, is closed.
- Everything between the two servers goes through an encrypted tunnel ([ADR-0049](../adr/0049-which-connections-between-services-are-encrypted-and-who-may-use-temporal.md)). Each server makes its own key.
- `api` has no certificate for Temporal any more.

**Tried on 2026-12-27** with the steps below, on the servers of `make pilot-test`, from the version before all this and with 500 events: `setup` took 35 s and `deploy` 100 s, the events and their copies were the same, and no service used the old login. *Not done on the real servers yet.*

**The order matters:** `setup` before `deploy`, because the services listen on the address of the tunnel; `deploy` stops before it changes anything if there is none. And `setup` must not start the services, because the images that run now do not know the new logins.

1. Add the four new passwords, **before** the update. Nobody sees them. Leave `tada_service` where it is, for the way back.

```bash
source dev/bind-tools.sh && for role in tada_api tada_orchestrator_worker tada_model_gateway tada_integrations; do openssl rand -hex 24 | sed 's/.*/"&"/' | SOPS_AGE_KEY_FILE=$PILOT_DIR/operator.age.key sops set --value-stdin $PILOT_DIR/secrets.sops.yaml "[\"postgres\"][\"$role\"]"; done
```

2. Do [Before](#before), with a fresh backup and no active run, and [open the sandbox server](#1-open-the-sandbox-server), which installs WireGuard there.
3. The tunnel and the firewalls. The services of the old version keep running, but reach the sandbox server no more:

```bash
TADA_NO_START=1 deploy/pilot/pilot setup
```

4. The new secrets go to the server with the new version. `secrets` would start the services, so copy them this way:

```bash
TADA_NO_START=1 deploy/pilot/pilot secrets
```

5. The new version. It makes the roles, migrates, and starts the services with their new logins:

```bash
deploy/pilot/pilot deploy
```

6. Do [Close, and check](#5-close-and-check), with the proof. It tries the way past the tunnel too.
7. Look at who is connected. The answer must have no `tada_service`. `tada_api` and `tada_model_gateway` appear only after somebody has used them, so open the pages first:

```bash
deploy/pilot/pilot ssh platform "docker exec tada-postgres-1 psql -U postgres -d tada -tAc 'SELECT DISTINCT usename FROM pg_stat_activity WHERE client_addr IS NOT NULL ORDER BY 1'"
```

8. Look at the tunnel. `latest handshake` must be of the last minutes:

```bash
deploy/pilot/pilot ssh platform wg show wg-servers
```

9. After a week, when you do not want to go back any more, remove the old password and the certificate of `api`, and commit the file. The certificate stays valid until it ends, so if a copy may be somewhere else, [replace the CA](change-temporal-certificates.md#withdraw-one-or-replace-the-ca).

```bash
source dev/bind-tools.sh && export SOPS_AGE_KEY_FILE=$PILOT_DIR/operator.age.key && sops unset $PILOT_DIR/secrets.sops.yaml '["postgres"]["tada_service"]' && sops unset $PILOT_DIR/secrets.sops.yaml '["temporal_certificates"]["api"]'
```

**If a service says `permission denied for table …`,** it lacks a right that its code needs: a mistake in tada, and not of yours. Go back, and report the line.

**The way back** is [the backup](restore-pilot.md) from before the update, with the commit that ran then. The old images alone do not work: the migration took the rights of `tada_service` away. `setup` of that commit closes the way through the tunnel again; the tunnel itself may stay.

## Mails about pauses and blocked tools for the first time

A timer looks every 2 minutes for what needs a person (TASK-40 [Messages to a person]). *Tried only in the rehearsal, not on the real servers.*

1. Do a normal update: [Before](#before), then `deploy`, then `setup`, which installs the timer. The old images do not have the command, so `setup` comes after `deploy`.
2. The first prints when the timer last looked, and the second what it saw. Without a pause, that is one line with a number:

```bash
deploy/pilot/pilot ssh platform systemctl list-timers tada-attention.timer
```

```bash
deploy/pilot/pilot ssh platform "grep -v '^#' /var/lib/prometheus/node-exporter/tada-attention.prom"
```

**A repository that tada has already paused** sends a mail at once, without why.

## The pages for the first time

The pages get an address of their own in the VPN, `http://10.78.0.254` (TASK-21.31 [Pages on the pilot]). tada moves there from `http://10.78.0.1:8080`, which no longer answers. No secret and no image is new. **The order matters:** `setup` before `deploy`, because Docker cannot publish on an address that does not exist; `deploy` stops before it changes anything if you forget.

1. For a phone, [prepare its block](set-up-pilot.md#a-phone) in `vpn-peers.conf`. No device may have the address `10.78.0.254`, and `AllowedIPs` on your devices must contain it, as `10.78.0.0/24` does.
2. Do [Before](#before) and [open the sandbox server](#1-open-the-sandbox-server).
3. The address, the rule of the firewall, and the pages with the images that run already:

```bash
deploy/pilot/pilot setup
```

4. The new version:

```bash
deploy/pilot/pilot deploy
```

5. Do [Close, and check](#5-close-and-check), with the proof.
6. Open `http://10.78.0.254`, log in, and look at a run and the backlog. Then open Forgejo in the same browser: in its developer tools, no request may have the cookie `tada_session`.
7. For the command line, set `TADA_API=http://10.78.0.254` and run `tada login` again. An assistant needs a new token too, because the command line keeps them for each address.

**The way back.** Check out the commit that ran before, and run `pilot deploy` and `pilot proof`. Look first whether the new version had a migration of the database; then only the [backup](restore-pilot.md) leads back. The second address may stay, because nothing answers there then. **To close only the pages at once,** `pilot ssh platform docker stop tada-api-1`: the command line stops too, and runs go on.

**Done on the real servers on 2026-12-26:** `setup` took 39 s and `deploy` 65 s. The login with GitHub worked on a computer and a phone. The page showed no evidence of gates: the storage still had the rights of an older version, because it sets them only when it starts. `tada-start` sets them each time now.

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
| 2026-12-22 | tada and the image of `minio`, without Debian and without opening the sandbox server | 7 minutes, of which 5 for the proof |
| 2026-12-26 | tada with ten migrations, without Debian and without opening the sandbox server | 7 minutes, of which 5 for the proof |
| 2026-12-26 | The pages for the first time, with `setup` and the sandbox server open | `setup` 39 s, `deploy` 65 s, the proof 6 minutes |

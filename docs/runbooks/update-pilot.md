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
- [ ] **From a version without tools for agents:** the new version needs two passwords, two keys and a file, and a rule of the firewall: [definitions and tools](#definitions-and-tools-for-the-first-time). `deploy` stops before it changes anything if you forget.
- [ ] **From a version before the review policies of TASK-21.38 [Review policies]:** nothing to prepare. Each repository gets the policy `never`, but every change in the pipeline `work` is still reviewed until the owner signs the [next version of the definitions](platform-config.md). So [choose the policies](../admin/repositories.md#choose-when-the-reviewer-works) before that.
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
| 2026-12-28 | `postgres/tada_mcp_gateway`, `postgres/tada_backlog_tools`, `mcp_keys/hook.key` and `mcp_keys/backlog.key`, and in `pilot.env` the setting `FORGEJO_OWNER`: [below](#definitions-and-tools-for-the-first-time) |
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
- [ ] **Did anything in `definitions/` change?** Then bring it into `platform-config` and [sign a version](platform-config.md#release-a-version). Until then, runs follow the version from before. If the new tada cannot follow that one, no run begins and [DefinitionsUnusable](../admin/alerts.md#definitionsunusable) fires.
- [ ] **The sandbox server has every snapshot and every image of a service.** Each line must begin with `ok`. What is missing comes with [`pilot ship`](../admin/repositories.md#7-bring-the-environment-to-the-servers), and the server stays closed for that:

```bash
deploy/pilot/pilot ssh platform docker exec tada-orchestrator-worker-1 orchestrator-worker environments
```

- [ ] **Did a file in `definitions/environments/` change?** Then build and ship its snapshot again. Until then, runs work with the one from before.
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
- Everything between the two servers goes through an encrypted tunnel ([ADR-0049](../adr/0049-encrypt-between-servers-and-only-the-orchestrator-uses-temporal.md)). Each server makes its own key.
- `api` has no certificate for Temporal any more.

**Tried on 2026-12-27** with the steps below, on the servers of `make pilot-test`, from the version before all this and with 500 events: `setup` took 35 s and `deploy` 100 s, the events and their copies were the same, and no service used the old login. **Done on the real servers on 2026-12-28,** [together with the tools](#several-first-times-at-once).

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

A timer looks every 2 minutes for what needs a person (TASK-40 [Messages to a person]). **On the real servers since 2026-12-28.** No repository has been paused there since, so such a mail was seen only in the rehearsal.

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

## Definitions and tools for the first time

TASK-21.33 [Signed definitions, pilot] brings two things that do not need each other:

- **Tools for agents:** `agentgateway`, `mcp-gateway` and `backlog-tools`, and a fourth port for sandboxes. Every tool stays hidden until an administrator approves it.
- **Signed definitions:** the repository `platform-config` on Forgejo, which the owner alone releases.

**Done on the real servers on 2026-12-28,** in another order: [several first times at once](#several-first-times-at-once).

**The order matters:** `deploy` before `setup`, as `setup` starts what is in the new `compose.yaml`, and the old images do not have the programs. And `platform-config` comes after both, because only the new version tells the check of the rules who the owner is.

**Update to the newest version before this one first,** with its own proof. Then this step has no migration, and going back is easy.

### Several first times at once

On 2026-12-28, one deployment brought the roles and the tunnel, the mails, and the tools. The tunnel then decides the order: `setup` comes before `deploy`, and nothing may start in between.

1. All new secrets of [the roles](#roles-and-the-tunnel-for-the-first-time) and of [the tools](#1-prepare-on-your-own-machine).
2. [Before](#before), with a fresh backup and no active run. It is the only way back, because there are migrations. Then [open the sandbox server](#1-open-the-sandbox-server).
3. `TADA_NO_START=1 deploy/pilot/pilot setup`, then `TADA_NO_START=1 deploy/pilot/pilot secrets`, then `deploy/pilot/pilot deploy`.
4. [Close, and check](#5-close-and-check), with the proof and the looks of each part.
5. The owner's key and `FORGEJO_OWNER` may come later. Then run `pilot secrets` again, and go on with [the definitions](#3-the-definitions).

### 1. Prepare, on your own machine

Nothing changes on the servers here.

1. **The owner** makes [the key](platform-config.md#make-a-key), and writes its public half into `$PILOT_DIR/definition-signers`:

```bash
echo "owner 1- $(cut -d' ' -f1,2 ~/.ssh/tada-definitions.pub)" >$PILOT_DIR/definition-signers
```

2. Write the name that the owner will have in Forgejo into `pilot.env`, as `FORGEJO_OWNER=<name>`. It must not begin with `tada-`.
3. Two passwords and two keys. Nobody sees them:

```bash
source dev/bind-tools.sh && for secret in '["postgres"]["tada_mcp_gateway"]' '["postgres"]["tada_backlog_tools"]' '["mcp_keys"]["hook.key"]' '["mcp_keys"]["backlog.key"]'; do openssl rand -hex 24 | sed 's/.*/"&"/' | SOPS_AGE_KEY_FILE=$PILOT_DIR/operator.age.key sops set --value-stdin $PILOT_DIR/secrets.sops.yaml "$secret"; done
```

### 2. The new version

1. Do [Before](#before) and [open the sandbox server](#1-open-the-sandbox-server).
2. The secrets and settings. The version that runs now ignores the new ones:

```bash
deploy/pilot/pilot secrets
```

3. The new version. Until the next step, the firewalls let no sandbox reach the tools:

```bash
deploy/pilot/pilot deploy
```

4. The rules of both firewalls:

```bash
deploy/pilot/pilot setup
```

5. Do [Close, and check](#5-close-and-check). The proof must say `permitted: port 8082, and only with the token of a run` and `exactly four open ports`. `DefinitionsUnknown` may fire until version 1 is signed.

### 3. The definitions

1. **The owner** makes their user in Forgejo. The command shows a password once. Log in at `http://10.78.0.1:3000`, which asks for a new one:

```bash
deploy/pilot/pilot ssh platform docker exec --user git tada-forgejo-1 forgejo admin user create --username <name> --email <name>@tada.example --random-password --must-change-password=true
```

2. The repository with the definitions of this checkout, its rules, and the owner's rights there:

```bash
deploy/pilot/pilot platform-config
```

3. The check of the rules must find no difference:

```bash
deploy/pilot/pilot ssh platform 'systemctl start tada-protection; journalctl --unit tada-protection --since -5min --no-pager'
```

4. **The owner** clones it, reads the definitions and [signs version 1](platform-config.md#release-a-version).
5. Within a minute it is stored. `refused` and `changed` must be 0, and `version` 1:

```bash
deploy/pilot/pilot ssh platform "systemctl start tada-attention; grep -v '^#' /var/lib/prometheus/node-exporter/tada-definitions.prom"
```

6. **The owner** shows that an unsigned version is refused, in the clone. The log then says `definitions: refused v2: it has no signature`, and a mail comes:

```bash
git tag v2 && git push origin refs/tags/v2
```

```bash
deploy/pilot/pilot ssh platform "docker logs --since 5m tada-orchestrator-worker-1 2>&1 | grep definitions:"
```

7. Delete the tag again, or the alert stays:

```bash
git push origin :refs/tags/v2 && git tag --delete v2
```

### 4. The tools

The command line needs the address of the pilot in each step: `TADA_API=http://10.78.0.254`.

**From the first approval on, every agent whose definition allows the tool has it,** also in the bug-fix flow. Do this only when the owner has agreed to that.

1. `tada tools` lists the tools of `backlog`. All wait for an approval. An agent for bug fixes can use only `search`, `read`, `ask`, `note` and `propose`; the others are for plans.
2. An administrator who logged in a short while ago reads each one, and approves exactly this text:

```bash
tada tools show backlog/<tool>
```

```bash
tada tools approve backlog/<tool> <sha256>
```

3. Let a model see the code of the test repository, whose data level is `none`:

```bash
tada repositories level mstarch-dk/tada-rehearsal eu "test run with the tools"
```

4. Start a run there with a small bug whose text also asks the agent to use the tools, and look at its transcript: the agent has the tools and gets an answer. In the mode `manual`, the run waits for your yes to the plan. This costs what a run costs, at most €2. What was called is in `tool_calls`:

```bash
tada run -pipeline bugfix -work-mode manual -model mistral-5-flash mstarch-dk/tada-rehearsal <file>
```

```bash
deploy/pilot/pilot ssh platform "docker exec tada-postgres-1 psql -U postgres -d tada -c 'SELECT server, tool, status, count(*) FROM tool_calls GROUP BY 1, 2, 3 ORDER BY 1, 2'"
```

5. Close the code again, also when the run failed. If agents should not have the tools yet, block each one:

```bash
tada repositories level mstarch-dk/tada-rehearsal none "the test run is over"
```

```bash
tada tools block backlog/<tool> "the test run is over"
```

### The way back

- **Only the tools, at once:** `tada tools block backlog/<tool> "why"` for each. Agents go on without them.
- **Only the definitions:** remove the lines in `definition-signers` and run `pilot secrets`. Nothing is copied any more, no run begins, and `DefinitionsUnknown` fires. To go back to older definitions instead, [sign them with the next number](platform-config.md#release-a-version).
- **All of it:** check out the commit that ran before, open the sandbox server, then `pilot deploy`, `pilot setup`, close, `pilot proof`. The containers go, and the port closes. The new secrets can stay in the file. Delete the repository `tada/platform-config` in Forgejo too, or `ProtectionDiffers` fires: the older check does not know the owner.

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
| 2026-12-28 | tada with five migrations, the tunnel, the roles and the tools for the first time, with `setup` and the sandbox server open for 2 minutes | `setup` 32 s, `secrets` and `deploy` less than 2 minutes; 15 minutes from the backup to the end of the proof |
| 2026-12-29 | tada with seven migrations, without Debian, `setup` and opening the sandbox server | `deploy` 54 s; 14 minutes from the backup to the end of the proof |

# Change a secret of the pilot

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): how the server administrator changes each secret on the two servers. All are in `secrets.sops.yaml` in your private directory, encrypted for two keys: yours and that of the platform server. The sandbox server has no secret of tada.

## The normal way

Open the file, change the value, and bring it to the server. Only services that use it restart:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot edit secrets
```

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot secrets
```

For a password that you choose freely, take `openssl rand -hex 24`. **Commit the encrypted file** in your private repository, so that a restore finds the right one.

`make pilot-test` changes these this way: the database passwords of `tada_migrator`, `tada_audit` and the role of each service, the storage key of `audit-copier`, the password of Grafana, and the key of the GitHub App.

**Tried on the real server on 2026-12-21,** each with a test that the new value works and the old one is refused: all of `postgres/*` except `superuser`, `minio/*`, `dex_client`, `grafana_admin`, `forgejo/*`, `run_token/*`, `temporal_certificates/*` and `backup/password`, and both SSH keys to the sandbox server. Not tried yet: what somebody else gives out (`github/*`, `github_app/*`, `provider_keys/*`, `alerts/*`, `backup/s3_*`), `protection/*` and `mcp_keys/*`.

## What each one needs

| Secret | Where a new one comes from | What else to do |
| --- | --- | --- |
| `postgres/*` except `superuser` | Choose it; only letters and digits | Nothing. The role gets it in the same step. Each belongs to one service, which restarts: `tada_api`, `tada_orchestrator_worker`, `tada_model_gateway`, `tada_integrations`, `tada_mcp_gateway`, `tada_backlog_tools`, and `tada_audit` to `audit-copier`. `tada_migrator` is only for migrations. After a leak, change only that one: [what it could do](../environments.md#roles-in-postgres) |
| `postgres/superuser` | – | Never used: the superuser works only on the server itself, without a password |
| `minio/*`, `dex_client` | Choose it | Nothing |
| `mcp_keys/hook.key`, `mcp_keys/backlog.key` | Choose it | Nothing. With the first, `agentgateway` shows itself to `mcp-gateway`; with the second, both show themselves to `backlog-tools`. `agentgateway` restarts and the others read the file again, so a call at that moment fails. Best without an active run |
| `grafana_admin` | Choose it | Nothing |
| `github/*` | The OAuth app at GitHub: **Generate a new client secret** | Afterwards, delete the old one at GitHub |
| `github_app/private.pem` | The page of the GitHub App: [github-app.md](github-app.md#change-the-key), with a command that needs no editor | Nothing restarts. Only `integrations` can read it. Look whether GitHub takes it, then delete the old one there |
| `provider_keys/*` | The provider | Nothing restarts; new calls use the new key. Then delete the old one at the provider. An empty value removes a provider |
| `alerts/*` | Your mail provider, your heartbeat service | Nothing |
| `backup/s3_*` | Hetzner Console → Object Storage | Delete the old key there, then run a backup |
| `backup/password` | – | **Not this way:** see below |
| `forgejo/*` | See below | |
| `protection/*` | [See below](#the-tokens-of-the-check) | |
| `run_token/*` | [change-run-token-key.md](change-run-token-key.md), with `run_token` in place of Secret and ConfigMap | The waiting times there hold here too, unless no run is active |
| `temporal_certificates/*` | See below | |

A restart takes some seconds. `model-gateway` waits until the calls that are under way have ended, usually less than a minute and at most 12.

## Tokens of Forgejo

Makes new tokens for `tada-bot` and `tada-run-admin`, writes them into the encrypted file and brings them to the server. Nothing is shown:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot forgejo-tokens
```

The old tokens still work. Remove them: the first command lists the names, the second removes one.

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform "docker exec tada-postgres-1 psql -U postgres -d forgejo -c 'SELECT t.id, u.name, t.name FROM access_token t JOIN \"user\" u ON u.id = t.uid ORDER BY t.id'"
```

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform "docker exec tada-postgres-1 psql -U postgres -d forgejo -c 'DELETE FROM access_token WHERE id = <id>'"
```

## The tokens of the check

The timer `tada-protection` compares the rules on Forgejo and GitHub with the list of protected paths ([protected-paths.md](protected-paths.md)). It has two tokens that can only read. Without them the check fails, and `ProtectionUnknown` fires; nothing else stops.

**`protection/forgejo_token`** belongs to `tada-run-admin`, with the scopes `read:admin` and `read:repository`. `pilot forgejo-tokens` makes it with the other two tokens of Forgejo, as above.

**`protection/github_token`** is a fine-grained token of the owner, because only an administrator of the repository sees who has an exception. Make it at GitHub under **Settings → Developer settings → Personal access tokens → Fine-grained tokens → Generate new token**:

- Name: `tada pilot: protection check`. Expiration: one year at most, and a reminder in your calendar a week before.
- Resource owner: the owner of the products. Repository access: **Only select repositories**, each repository in [definitions/products](../../definitions/products/).
- Repository permissions: **Administration: Read-only** and **Contents: Read-only**. *Metadata* comes by itself. Nothing else, and nothing for the account.

Put it in the encrypted file without an editor, and bring it to the server. The command waits for the token; paste it and press Ctrl-D:

```bash
source dev/bind-tools.sh && jq -Rs 'rtrimstr("\n")' | SOPS_AGE_KEY_FILE=$PILOT_DIR/operator.age.key sops set --value-stdin $PILOT_DIR/secrets.sops.yaml '["protection"]["github_token"]'
```

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot secrets
```

Then run the check, and look at what it says. It must not say `the token may not see who has an exception`:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform 'systemctl start tada-protection.service; journalctl --unit tada-protection --since -5min --no-pager'
```

Delete the old token at GitHub afterwards. When a token expires, the check fails with `status 401`, and `ProtectionUnknown` comes within about an hour and a quarter.

## Certificates for Temporal

They are valid for one year; an alert comes three weeks before the end. [change-temporal-certificates.md](change-temporal-certificates.md) says how to make them. The key of the CA is `temporal_ca_key` in `operator.sops.yaml`, and goes to no server. For a new CA, make the files in memory, and bring them into the encrypted files without an editor:

```bash
source dev/bind-tools.sh && export SOPS_AGE_KEY_FILE=$PILOT_DIR/operator.age.key D=/dev/shm/pilot-certs
deploy/temporal-certs.sh $D orchestrator-worker temporal-namespace temporal-ui
for f in $(cd $D && ls -d */*); do jq -Rs . $D/$f | sops set --value-stdin $PILOT_DIR/secrets.sops.yaml "[\"temporal_certificates\"][\"${f%/*}\"][\"${f#*/}\"]"; done
jq -Rs . $D/ca.key | sops set --value-stdin $PILOT_DIR/operator.sops.yaml '["temporal_ca_key"]'
deploy/pilot/pilot secrets
```

New files alone restart nothing, so restart Temporal and its clients. Then delete the files in memory:

```bash
deploy/pilot/pilot ssh platform docker restart tada-temporal-1 tada-orchestrator-worker-1 tada-temporal-ui-1
```

```bash
rm -r /dev/shm/pilot-certs
```

## The password of the backup

The old backups are encrypted with it. So add the new one first, and change the file only afterwards. Both commands ask for what they need:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform -t "bash -c 'set -a; . /etc/tada/pilot.env; . /run/tada/env/backup.env; RESTIC_REPOSITORY=\$BACKUP_REPOSITORY restic key add'"
```

Put the same password in `secrets.sops.yaml`, bring it to the server, and remove the old one with `restic key list` and `restic key remove <id>` in the same way. Make a backup before you remove the old one: it shows that the new one works.

## Keys that the servers made themselves

**After `pilot setup` or `pilot tunnel`, run `pilot proof`.** Until it has passed, no sandbox starts.

| Key | How to change it |
| --- | --- |
| Of the server, for the secrets: `/etc/tada/age.key` | Delete it, `pilot setup`, `pilot secrets`. **If it was stolen, change every secret too:** whoever has it and an old copy of the file can read them |
| SSH to the sandbox server: `/etc/tada/ssh/worker`, `logs` | Delete the file and its `.pub`, `pilot setup`, then `pilot secrets`. `setup` needs `sandbox_maintenance = true` for as long as it runs |
| Tunnel between the two servers: `/etc/wireguard/servers.key`, one on each | `pilot tunnel new` makes both again and exchanges their public halves. No run may be active, and the internet can stay closed. The keys do not expire |
| VPN: `/etc/wireguard/private.key` | Delete it, `pilot setup`, and give every device the new public key |

## Yours

- **The key of a device for the VPN:** change its block in `vpn-peers.conf`, then `pilot setup` and `pilot proof`. Removing the block locks the device out at once. `setup` stops if the sandbox server does not answer; then this locks a device out until the next set-up: `pilot ssh platform wg set wg0 peer <public key> remove`.
- **Your SSH key:** put the new one in `/root/.ssh/authorized_keys` of both servers, try it, remove the old one there and in `terraform.tfvars`. Terraform does not change running servers for this.
- **`operator.age.key`:** make a new one, put its public half in `.sops.yaml` and run `sops updatekeys` for both files. Then change every secret if the old one was stolen.
- **`HCLOUD_TOKEN`:** make a new one in the Console, `pilot edit operator`, delete the old one.

# deploy/pilot/

The two servers on which tada (Think, Architect, Develop, Assure) works on a real repository for the first time. The decisions are in [ADR-0005](../../docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) (two servers, gVisor, firewalls) and [ADR-0024](../../docs/adr/0024-run-the-platform-server-with-docker-compose.md) (Docker Compose). [deployment.md](../../docs/architecture/deployment.md) shows what reaches what.

**State, 2026-12-28: both servers run,** without a real repository so far. [tada-rehearsal](https://github.com/mstarch-dk/tada-rehearsal) is there for tests since 2026-12-26. The proof passed on them, and a backup was restored on an empty server. `integrations`, which opens pull requests on GitHub, runs there since 2026-12-24, and opened its first pull request from there on 2026-12-26: [how it was added](../../docs/runbooks/update-pilot.md#integrations-for-the-first-time). Since 2026-12-28, the servers talk through an encrypted tunnel, each service has its own role in Postgres, the owner signs the definitions, and the tools for agents are there, with none approved. `test/` rehearses changes with two containers.

| You want to | Read |
| --- | --- |
| Order and set up the servers, with prices | [set-up-pilot.md](../../docs/runbooks/set-up-pilot.md) |
| Update them | [update-pilot.md](../../docs/runbooks/update-pilot.md) |
| Change a secret | [change-pilot-secrets.md](../../docs/runbooks/change-pilot-secrets.md) |
| Release definitions, or change the key for them | [platform-config.md](../../docs/runbooks/platform-config.md) |
| Change or revoke the key for GitHub | [github-app.md](../../docs/runbooks/github-app.md) |
| Restore a backup | [restore-pilot.md](../../docs/runbooks/restore-pilot.md) |

## Files

| Path | What it does |
| --- | --- |
| `pilot` | The command of the server administrator. It works over SSH from your machine |
| `terraform/` | Servers, private network, Hetzner's Cloud Firewall. `terraform.sh` runs the pinned version in a container |
| `common/` | Packages, SSH, the tunnel, and metrics of both servers. `versions.env` has the versions that Debian does not update |
| `platform/` | Services, firewall, secrets, backup and restore, telemetry |
| `sandbox/` | gVisor, firewall, and `docker-proxy` |
| `proof.sh` | Tries to get out, from a sandbox and after an escape. No sandbox starts until it has passed |
| `test/` | The rehearsal |

**What belongs to one installation is not here:** addresses, settings, encrypted secrets and the state of Terraform are in a private directory, `$PILOT_DIR`. This repository is public.

## Rules that hold it together

- **The platform connects to the sandbox server, never the other way round.** It fetches metrics and logs too.
- **Between the servers everything goes through the tunnel** `wg-servers` ([ADR-0049](../../docs/adr/0049-encrypt-between-servers-and-only-the-orchestrator-uses-temporal.md)): use `PLATFORM_IP` and `SANDBOX_IP` of `common/addresses.env`. The `_PRIVATE_IP` ones are Hetzner's network, which is not encrypted; only the tunnel and SSH of the server administrator use it.
- **The worker's SSH key opens one socket,** that of `docker-proxy`. The server administrator's key opens everything.
- **No sandbox before the proof.** `docker-proxy` compares the server with the [record](../../internal/dockerproxy/README.md#the-proof-of-the-server) of `proof.sh`. A new command that changes a server must call `unproven` in `pilot` first, and a new file on which the isolation depends belongs in the record.
- **A new connection between two services** needs a network in `platform/compose.yaml` and a line in [services.md](../../docs/architecture/services.md#allowed-connections). `make test` compares them.
- **A published port** is on the address of the VPN or of the tunnel. Docker ignores the rules in `input`; those in `forward` count. **The address `10.78.0.254` belongs to `api` alone,** because a browser sends the cookie of a session to every port of its address.
- **Only `integrations` can write to GitHub.** Only its container mounts the key of the app, and `platform/firewall.nft` lets it reach the addresses in `platform/github-addresses.txt` and nothing else on the internet but DNS. Nothing connects to it, so the timer `tada-github` runs `integrations check` in its container every 5 minutes.
- **Agents reach tools only through `agentgateway`.** It asks `mcp-gateway` about each call, and neither it nor a sandbox reaches Postgres. Only public keys of the owner are here, in `definition-signers`; the private one is on no server ([ADR-0036](../../docs/adr/0036-the-owner-signs-each-version-of-the-definitions.md)).
- **A new secret** needs a line in `new-secrets.sh`, one in `platform/secrets.sh`, and a row in the runbook.

## Tests

```bash
make pilot-test                 # 20 to 30 minutes; needs 4 GB of memory and the internet
QUICK=1 make pilot-test         # Terraform, alert rules and telemetry only: seconds
make pilot-test STEP=protected  # one step again, on the servers that the last run left
make pilot-test STEP=remove     # remove these servers
```

The images that a run downloads, about 3 GB, stay in the volumes `tada-pilot-test-*` for the next one. Each run removes what earlier ones left of tada's own images, so that the volumes stay at about 7 GB. When no rehearsal runs or has left its servers, you may delete the volumes: the next run makes them again, and takes longer.

### Run a step again

After a failed step, the rehearsal goes on with the steps that do not need it. At the end it lists all that failed or did not run, and leaves its servers running, with about 3 GB of memory. Repair the mistakes, and run only those steps again:

1. **A mistake in `test/`:** `make pilot-test STEP=protected,secret`, with the names of the steps.
2. **A mistake in what runs on the servers** (`platform/`, `sandbox/`, `common/`, a service): put `deploy` first, as in `STEP=deploy,protected`. It builds tada and brings your changes to both servers.
3. **At the end, a full run.** Steps that you run again never count as a passed `pilot-test`, and `make check` refuses `STEP` and `QUICK`.

To work on a step that does not fail, start with `KEEP=1 make pilot-test`. The servers belong to the worktree that started them, and the next full run of any worktree removes them. Do so yourself when you are done.

| Step | What it does | Needs |
| --- | --- | --- |
| `terraform`, `rules` | The checks that need no servers | |
| `servers`, `private` | Two empty servers and new secrets. Only a full run does this | `terraform`, `rules` |
| `deploy` | Set-up and deployment | `private` |
| `tokens` | Users and tokens in Forgejo, and the worker's way to the sandbox server | `deploy` |
| `tunnel` | What the private network shows of a request of a sandbox, a restart of each end, and new keys | `tokens` |
| `proof` | The proof of ADR-0005, 6 to 15 minutes | `tokens` |
| `services` | A product with a service: what tada says while its image is missing, that nothing can fetch it, and `pilot ship` | `proof` |
| `proof-ends` | What ends the proof | `proof` |
| `vpn` | Ports from the internet, and the VPN | `tokens` |
| `pages` | The pages at their own address: the login up to GitHub, that no other service gets the session, and the way there from a server without them | `vpn` |
| `between` | Which service reaches which | `tokens` |
| `database` | Roles, and the audit log | `tokens` |
| `metrics` | Metrics, logs, and the alerts for stopped services | `tokens` |
| `github` | The key of the app, and its change | `tokens` |
| `protected` | The check of the protected paths | `vpn` |
| `tools` | A call through `agentgateway`: refused without the token of a run and before an approval, answered and recorded after it | `tokens` |
| `definitions` | `platform-config`, a signed version, refused ones, and a version that somebody wrote into Postgres | `tokens` |
| `secret` | Changed passwords and keys | `tools` |
| `backup` | A backup, and a start with an empty `/run` | `vpn` |
| `restore` | Restore on an empty server. It replaces the platform server, so it does not run after any failure | all others |

A new step in `test/run.sh` needs its name in `steps` and what it depends on in `needs`. It must also be able to run a second time, and leave nothing for later steps in a variable.

### What it shows

| Shown by the rehearsal | Open until the real servers |
| --- | --- |
| Set-up of empty servers, deployment, start after Docker restarts | Terraform creates what it plans; a reboot |
| From a sandbox under gVisor only four services answer. After an escape, with the server's firewall off, the platform server has four open ports in the tunnel, and none on its private address | Hetzner's Cloud Firewall. A rule in the container plays its part, so closing the internet after an escape is **not** shown |
| No sandbox starts before the proof, after a change of the firewall, after a way to the internet was open, or after a new set-up and deployment. A restart of Docker changes nothing | The same after a restart with another kernel |
| The image of a service arrives with the snapshot while the sandbox server is closed, under the checksum of the environment, and starts under gVisor. tada names a missing one, and `docker-proxy` fetches none | A whole run with a service |
| No TCP port answers from outside; the VPN leads to the services | The same from the real internet |
| The metadata address is blocked for everybody but root | The real metadata address |
| Services reach only what is on the list | |
| On the private network, a request of a sandbox is not readable; the tunnel comes back after a restart of either end, and with new keys | The same on Hetzner's network, and the speed |
| Each service has its own role in Postgres. None is a superuser, can change the audit tables, does the work of another service or reaches another database; nobody connects as the administrator | |
| The audit log is copied, a copy cannot be deleted, and a metric shows when the copying stops | |
| Changed passwords and keys of tada's database roles, `audit-copier` and Grafana. Those of `tada_api` and of the storage of `audit-copier` were seen to stop working | Changing each of the others |
| Backup, and restore on an empty server. The audit log equals its copy afterwards, and goes on | The time with real data and Hetzner's storage |
| `integrations` reaches Postgres, Forgejo and the real GitHub, and listens on no port. It takes a new key without a restart, and the old one is not needed any more | A pull request on GitHub, and its merge in tada: seen on the real servers on 2026-12-26 |
| A key that GitHub refuses, and a GitHub that does not answer, are noticed; the signatures are checked by a stand-in | The same with the real GitHub |
| A pause of tada and a changed tool raise an alert, which has no text of an agent or a stranger and does not end while nobody can look | The mail itself, and a pause after real runs |
| A stopped service raises an alert; rules for disk, backup and audit log have unit tests | A mail that arrives; a disk that really fills up |
| The check of the protected paths finds a repository on Forgejo without rules and missing rulesets on a stand-in for GitHub, raises an alert, and finds nothing once the rules are set. Its token for Forgejo cannot set them | The real GitHub, and whether the real token sees the exceptions |
| The pages answer at an address of their own. Forgejo, Grafana, Dex and the Temporal UI do not get the cookie of a session, and a page of Forgejo cannot use it | The same in a browser |
| A tool answers only with the token of a run, and only after an administrator approved it | An agent with a real model that uses one: seen on the real servers on 2026-12-28 |
| Only what the owner signed becomes a version of the definitions. A tag without a signature or with another key raises an alert, and `tada-bot` cannot write to the repository | The owner's real key, and the mail: seen on the real servers on 2026-12-28. A wrong key was tried only here |
| The login leads to GitHub | The login with GitHub |

## Open

- **Some changes do not end the proof:** those by hand on the platform server and those in Hetzner's Cloud Firewall. A person has to run it again then. The data level `none` of a new repository is a second barrier: do not raise it before the proof has passed.
- **`integrations` can ask any DNS server,** as every service with a way out. Somebody who controls it could send out data that way, or through GitHub itself.
- **`GitHubUnusable` is about GitHub only.** When `integrations` cannot use Forgejo, or staging of a repository is damaged, only its log says so.
- **Traces go nowhere:** the pilot has no collector and no Tempo yet. Nothing else depends on them.
- **The backups keep runs that tada has deleted** for up to about 6 months more, but no transcripts; see [ADR-0027](../../docs/adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md).
- **The copy of the audit log is on the same server as the database.** It shows what a service or the role for migrations changed. Whoever takes over the whole platform server can delete both, and then only the nightly backup is left. A locked bucket at Hetzner would change that. It needs a name and region that can be set.
- **Snapshots of environments** are built on the machine of the server administrator, and `pilot ship` brings them, with the images of their services, to the sandbox server, which has no internet ([how](../../docs/admin/repositories.md#7-bring-the-environment-to-the-servers)). It goes past `docker-proxy`, so nothing stops it before the proof.
- **The clock of the sandbox server** is set only during maintenance, because nothing may go out otherwise. An alert comes when it is wrong by 30 seconds.
- **Whoever takes over the platform server can delete the backups,** because restic needs that right to clean up. Versioning of the bucket helps only as long as nobody deletes the versions too.

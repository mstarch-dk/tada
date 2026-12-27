# Order and set up the two servers of the pilot

[Contents for administrators](../admin/README.md)

For the owner of tada (Think, Architect, Develop, Assure): what to order, what it costs, which accounts and keys you need, and in which order to do it. The design is in [ADR-0005](../adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md) and [ADR-0024](../adr/0024-run-the-platform-server-with-docker-compose.md), and the code in [deploy/pilot/](../../deploy/pilot/README.md).

Both servers run since 2026-12-21. Steps 1 to 3 cost nothing. Step 4 creates the servers, and from then on they cost money.

## What it costs

Hetzner's public prices on **2026-12-20**, in euros per month, without VAT. The price of a server includes its IPv4 address.

| | Recommended: Helsinki | Nuremberg | If Hetzner has them: cost-optimized |
| --- | --- | --- | --- |
| Platform server, 4 vCPU and 8 GB | CPX32: 30.49 | CPX32: 35.99 | CX33: 8.99 |
| Sandbox server, 8 vCPU and 16 GB | CPX42: 59.49 | CPX42: 69.99 | CX43: 16.49 |
| Object storage for backups, up to 1 TB | 6.49 | 6.49 | 6.49 |
| **Total** | **96.47** | **112.47** | **31.97** |

- **The sandbox server is larger than ADR-0005 assumed.** It had 8 GB in mind, for about €36. But the files of a run are in memory: an agent on market-radar may use 7 GB, and two work at the same time ([ADR-0026](../adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md)). On a smaller server, the second one waits.
- **Look for CX first.** Hetzner's page calls these types limited, and "currently not available" on that day. The page showed a similar line at other types too, so only the Console tells. It can change within a day: on 2026-12-21 CX33 was sold out in the morning, and in stock in Helsinki in the afternoon. Since then the servers are a CX33 and a CX43. CX33 and CX43 have the same size, and older processors. The type can be changed later.
- Hetzner bills by the hour, so deleting the servers ends the costs. Servers that are switched off still cost money.
- Not included: what the models cost, and a mail account for alerts if you have none.
- Sources: [cost-optimized](https://www.hetzner.com/cloud/cost-optimized), [regular performance](https://www.hetzner.com/cloud/regular-performance), [object storage](https://www.hetzner.com/storage/object-storage/). **Compare with the Console before you order.**

## 1. Accounts and keys

You make all of them yourself. **Never paste one into a chat, an issue or a file of this repository.** Step 2 says where they go.

| # | What | Where | Goes into |
| --- | --- | --- | --- |
| 1 | An SSH key with a passphrase, if you have none: `ssh-keygen -t ed25519` | Your machine | Its public half: `terraform.tfvars` |
| 2 | A project `tada-pilot` with nothing else in it, and an API token with read and write | [Hetzner Console](https://console.hetzner.com/) → Security → API tokens | `operator.sops.yaml` |
| 3 | A second project `tada-backup`, with a private bucket with versioning and without object lock, which would keep old backups from being deleted, and S3 credentials. Take another location than that of the servers, such as `fsn1` for servers in Helsinki, and a name with a random end, because all customers share the names: `tada-backup-` and `openssl rand -hex 4`. A key opens every bucket of its project, so nothing else may be there | Hetzner Console → Object Storage | `secrets.sops.yaml`, and the address of the bucket in `pilot.env` |
| 4 | An OAuth app "tada pilot", with the homepage `http://10.78.0.254` and the callback `http://10.78.0.1:5556/dex/callback` | [GitHub](https://github.com/settings/applications/new) | `secrets.sops.yaml` |
| 5 | tada's GitHub App, with the rules on the product first, and a key only for the pilot | [github-app.md](github-app.md) | The key: `secrets.sops.yaml`. The client ID and the installation number: `pilot.env` |
| 6 | The key of a model provider, with a spending limit. Not the key that you use elsewhere | The provider | `secrets.sops.yaml` |
| 7 | A mail server that takes mail on port 587 with a password | Your mail provider | `secrets.sops.yaml` and `pilot.env` |
| 8 | A check that sends you a message when nothing arrives for 15 minutes, such as a free one at [healthchecks.io](https://healthchecks.io/). It is the only thing that notices when the whole platform server is gone | Such a service | `secrets.sops.yaml` |
| 9 | WireGuard on your machine | [wireguard.com/install](https://www.wireguard.com/install/) | Its public key: `vpn-peers.conf` |

## 2. Your private directory

It holds everything that belongs to your installation, encrypted where it is secret. It must be outside this repository, which is public.

```bash
export PILOT_DIR=~/tada-pilot && deploy/pilot/pilot init
```

1. **Copy `operator.age.key` to a safe place,** such as your password manager. Without it and the server, nobody can read the backup.
2. Fill in `terraform.tfvars`, `pilot.env` and `vpn-peers.conf`. Nothing in them is secret. For the first set-up, give your own address in `bootstrap_ssh_from` and in `BOOTSTRAP_SSH_FROM`, and set `sandbox_maintenance = true`.
3. Put the secrets of step 1 in place of `set-me`. Your editor opens, and nothing is stored in plain text:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot edit secrets
```

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot edit operator
```

The bot tokens of Forgejo stay `set-me`; step 6 makes them. Passwords between the services, certificates and keys are made already.

A private git repository for this directory is a good idea. Leave out `operator.age.key`, `.terraform/` and `terraform.tfstate*`.

## 3. Look at the plan

The token goes from the encrypted file to Terraform, without showing up anywhere:

```bash
source dev/bind-tools.sh && cd ~/tada-pilot && SOPS_AGE_KEY_FILE=operator.age.key PILOT_DIR=$PWD sops exec-env operator.sops.yaml "$OLDPWD/deploy/pilot/terraform/terraform.sh plan"
```

It must say `7 to add, 0 to change, 0 to destroy` with one SSH key.

## 4. Create the servers: from here on it costs money

The same command with `apply` instead of `plan`. It asks before it does anything. Then put `platform_address` from its output into `pilot.env`.

## 5. Set them up

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot setup
```

- **Compare the fingerprint** that `ssh` shows for each server with the one in the Console of Hetzner (server → Console → the text while it started). Only then answer `yes`. If the text has scrolled away, reset the root password under Rescue, log in on the Console and run `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`. The server hangs up after two minutes without an answer (`Broken pipe`); then run `setup` again.
- It also connects the two servers with an encrypted tunnel, and stops if that does not work.
- At the end it prints the public key of the VPN. Your WireGuard configuration is:

```text
[Interface]
PrivateKey = <made on your machine>
Address = 10.78.0.2/24

[Peer]
PublicKey = <printed by setup>
Endpoint = <address of the platform server>:51820
AllowedIPs = 10.78.0.0/24
PersistentKeepalive = 25
```

Give each device an address of its own from `10.78.0.2` on, but not `10.78.0.254`: that one belongs to the pages. Connect, and try `ping 10.78.0.1`. **Then close the door that you came through:** empty `BOOTSTRAP_SSH_FROM` in `pilot.env` and run `setup` again; remove `bootstrap_ssh_from` from `terraform.tfvars` and run `apply` again. If you lock yourself out, Hetzner's rescue system gets you back in.

## 6. Start tada

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot secrets
```

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot deploy
```

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot forgejo-tokens
```

The first deployment downloads about 3 GB. Until the last command, `orchestrator-worker` and `integrations` cannot use Forgejo. Then look whether GitHub takes the key of the app:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform docker exec tada-integrations-1 integrations check
```

| Over the VPN | |
| --- | --- |
| tada: the pages, and the address for the command line | `http://10.78.0.254` |
| Forgejo | `http://10.78.0.1:3000` |
| Grafana, user `admin`, password in `secrets.sops.yaml` | `http://10.78.0.1:3002` |
| Temporal | `http://10.78.0.1:8233` |

Open the pages in a browser and log in with GitHub. For the command line, build it with `make build`:

```bash
TADA_API=http://10.78.0.254 bin/tada login
```

It is HTTP without TLS: the VPN encrypts, and there is no public name for which to get a certificate. The browser therefore says "not secure". **Open tada only while the VPN is on, and leave it on in foreign networks:** without it, somebody there could answer at this address ([ADR-0035](../adr/0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md)).

**tada has an address of its own,** because a browser sends the cookie of a login to every port of an address. Never publish another service there.

### A phone

It reaches everything in the VPN, as your computer does. Install the app of [WireGuard](https://www.wireguard.com/install/), let it make a key, and enter the same configuration as above with another address, such as `10.78.0.3/24`. Put its public key in a block of its own in `vpn-peers.conf`, with `AllowedIPs = 10.78.0.3/32`, then run `pilot setup` and `pilot proof`; `setup` needs `sandbox_maintenance = true`. If you lose the phone, [lock it out](change-pilot-secrets.md#yours).

## 7. The proof, before any real repository

1. Remove `sandbox_maintenance = true` from `terraform.tfvars`, then `apply`. From then on the sandbox server has no internet.
2. Run the proof of ADR-0005. **Until it has passed, no sandbox starts,** for any repository: a run ends at once and says so. It takes about 5 minutes, and also switches the firewall of the sandbox server off and on again:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot proof
```

3. Repeat the trial of TASK-12.1 and the contract of the sandboxes on this server, as the notes of TASK-12.15 say. **The checks of market-radar run once only,** because they are heavy.
4. Stop a service and wait for the mail; fill the disk with `fallocate` to over 80% and wait for the other; remove the file.
5. Restore a backup on an empty server, and write down the time: [restore-pilot.md](restore-pilot.md).

**Run the proof again after every change to the servers.**

| Change | Who notices |
| --- | --- |
| `pilot setup`, `pilot deploy`, another kernel, a changed `firewall.nft`, `daemon.json` or `images.env` on the sandbox server, or its way to the internet open | tada. No sandbox starts until the proof has passed again |
| Changes by hand on the platform server, and changes in Hetzner's Cloud Firewall | **Only you** |

Leave the data level of a real repository at `none` until the proof has passed. `pilot ship`, which brings a snapshot there, goes past this check: use it for a real repository only after the proof.

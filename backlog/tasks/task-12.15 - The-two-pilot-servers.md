---
id: TASK-12.15
title: The two pilot servers
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-22T07:47:43Z'
field_updated_at:
  status: '2026-12-21T22:48:47.526Z'
  content: '2026-12-22T07:47:43.710Z'
labels:
  - phase-1
  - infrastructure
  - security
milestone: m-1
dependencies:
  - TASK-12.5
  - TASK-4
references:
  - docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md
  - docs/adr/0012-mvp-infrastructure-cut-list-and-growth-path.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 56000
workflow_history:
  - at: '2026-12-21T22:24:44Z'
    checked: {ac: [3]}
  - at: '2026-12-21T22:48:47Z'
    from: In Progress
    status: Done
    checked: {ac: [5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A real repository may only run on the servers of ADR-0005, where sandboxes and credentials are apart. How the platform server runs tada's services is still open there. The servers cost money each month: the owner approves the order and the price first.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 It is decided and recorded how the platform server runs tada's services
- [x] #2 Both servers, the private network and both firewalls are created from Terraform, and no secret is in its files or in user data
- [x] #3 The proof of ADR-0005 passes on the servers themselves, also with the firewall of the sandbox server switched off, and the provider refuses real repositories until it has
- [x] #4 Nothing is reachable from the internet; people use a VPN
- [x] #5 Secrets are kept with SOPS, and changing each of them is described and was tried
- [x] #6 A backup of Postgres and Forgejo was restored on an empty server, and the time is recorded
- [x] #7 Metrics and logs of both servers are visible, and a full disk or a stopped service raises an alert
- [x] #8 An update of both servers was done by following a written procedure
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Proposed ADR: how the platform server runs the services, with alternatives
2. Terraform for both servers, the private network and the firewalls; validated and tested without credentials
3. Set-up of both servers as code: host firewalls, Docker, gVisor, docker-proxy, VPN, SOPS, backup and restore, metrics, logs, alerts
4. Local tests in throwaway containers
5. Order plan with prices, runbooks for secrets, restore and updates, diagrams
6. Pull request; then the owner decides about the order. Nothing is ordered before that

7. Criterion 3, planned 2026-12-21 and shown to the owner, who has not yet said to build it. docker-proxy on the sandbox server refuses every sandbox until the proof has passed for the current state of the server. It applies to all repositories on the pilot: tada cannot tell a real one, and a forgotten mark would open the gap. Only the pilot switches it on, by a setting of docker-proxy; compose, kind and the tests stay as they are.
   a. internal/dockerproxy: refuse networks/create, and containers/create except the probe of the kernel, unless the record of the proof is there and fits. Listing and removing stay allowed. Read the record at each request.
   b. deploy/pilot/proof.sh writes /etc/tada/proof already: the time, and sha256 of firewall.nft, daemon.json and images.env. Add the release of the kernel. Give docker-proxy the directories read-only, not single files, which would be stale after a replacement. images.env on that server is written with umask 077, so docker-proxy cannot read it yet; it holds no secret.
   c. The record is deleted by pilot setup, by pilot deploy (for both servers), by common/metrics.sh when the sandbox server reaches the internet, and by proof.sh when it begins. A restart alone keeps it.
   d. The worker asks at the start of a run and ends it at once with a clear message for a person, without tries: the server has not passed the proof since its last change, run pilot proof.
   e. Tests: unit tests; in deploy/pilot/test/run.sh a sandbox is refused before the proof, allowed after it, and refused again after a changed firewall, a deployment and an open internet access.
   f. set-up-pilot.md (the contract of the sandboxes then comes after the proof), update-pilot.md, deploy/pilot/README.md, threat model, deployment.md.
   Not caught: changes by hand on the platform server or in its Cloud Firewall. The runbook keeps asking for the proof after those, and the data level none stays a second barrier.
8. After the merge, with the owner's yes: update both servers by update-pilot.md, run the proof, and show on the real server that a sandbox is refused before it. Then tick criterion 3.
9. Criterion 5, together with the owner: new values for github/client_secret, provider_keys/mistral, backup/s3_*, alerts/smtp_password and alerts/heartbeat_url. The owner makes them and puts them in with pilot edit secrets; then pilot secrets, and a test that the new one works and the old one is refused.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.1: repeat the trial on the sandbox server, with dev/baseline/compare-runtimes.sh and BASELINE_RUNTIME=runsc make baseline-test.

From TASK-12.5: SANDBOX_HOST=ssh://... SANDBOX_IMAGE=... SANDBOX_RUNTIME=runsc go test -tags sandbox ./internal/sandbox/docker runs the contract on the sandbox server. It starts containers in the network of the host and needs alpine and postgres images there. ssh should share one connection (ControlMaster), which makes a call more than twice as fast. Files of a run are kept in memory, so plan memory for them. The provider needs an existing Docker network from which the platform server is reachable.

Prepared up to the order (2026-12-20); nothing is ordered, and no criterion is ticked.

Done: ADR-0024 (Proposed: Docker Compose on the platform server), Terraform, set-up, proof, backup, restore and telemetry in deploy/pilot/, four runbooks in docs/runbooks/, and make pilot-test, which rehearses all of it with two containers in place of the servers.

Open, and where:
- The order: docs/runbooks/set-up-pilot.md has the prices and the accounts that the owner makes.
- On the real servers: Hetzner's Cloud Firewall and metadata address, GitHub login, a mail that arrives, the trial of TASK-12.1 (one single run, because market-radar's checks are heavy), the contract of the sandboxes, a restore with its time, an update by the procedure, and changing each secret.
- The provider does not refuse real repositories before the proof has passed. proof.sh writes /etc/tada/proof on the sandbox server; nothing reads it yet. Criterion 3 needs it.
- The role tada is still a superuser of Postgres; after TASK-5, postgres-databases in deploy/pilot/platform/compose.yaml must use its roles.
- The sandbox server needs 16 GB, not the 8 GB of ADR-0005: files of a run are in memory.

TASK-12.10 was merged without the refusal of criterion 3. Until it exists, the data level none of a new repository keeps runs away from models, and a person must not raise it before the proof has passed.

After TASK-5 (2026-12-20): the platform server uses its roles. Migrations run as tada_migrator, the services as tada_service, audit-copier as tada_audit, each with its own secret; no service has the administrator. This replaces the note above about the superuser. audit-copier copies to a bucket with object lock in MinIO on the same server; backup, restore, rotation and two alerts cover it, and make pilot-test shows it.

Open decision, for TASK-3: how long a hosted environment locks the copies. Until then MinIO's 30 days in the mode governance hold. A locked bucket outside the platform server needs that decision too.

## Where we are, 2026-12-20 in the evening: ready to order, nothing ordered

**State.** Pull request 50 has everything in the repository: conflicts with main resolved, `make check` passed, including a full `make pilot-test`. It is not merged; the owner does that. The Hetzner project has no servers, and there is no Terraform state yet.

**Done by the owner:** `pilot init` made the private directory `~/tada-pilot`. The Hetzner API token is stored in `operator.sops.yaml` and works. `terraform.tfvars` has the SSH key, the owner's address and `sandbox_maintenance = true`. `pilot.env` has the first administrator, the backup bucket and the mail settings.

**The plan** ran with the real token: 7 to add, 0 to change, 0 to destroy. CPX32 and CPX42 in Helsinki, 89.98 euro a month without VAT, read from Hetzner's API; the backup storage is 6.49 on top. CX33 and CX43 were sold out in Helsinki, Nuremberg and Falkenstein.

**The owner has NOT approved the order yet.** They want to provision on 2026-12-21. Ask for a clear yes to the price and the SSH key before `apply`.

**To resume**, with docs/runbooks/set-up-pilot.md:

1. Before paying: the owner confirms that the SSH key in `terraform.tfvars` is the right one (it was chosen by its name) and knows its passphrase; that `operator.age.key` has a copy outside this machine; and that nothing which an account gives out is still `set-me` in `pilot edit secrets` (not checked; the two of `forgejo` stay).
2. Before paying: WireGuard on the owner's computer, and its public key in `vpn-peers.conf`. Still empty.
3. Compare the owner's public address with `bootstrap_ssh_from` in `terraform.tfvars` and `BOOTSTRAP_SSH_FROM` in `pilot.env`. It can have changed overnight.
4. Run the plan again: 7 to add. Look whether CX33 and CX43 are back.
5. After the owner's yes: `apply`. From here on it costs money. Put the address of the platform server in `PLATFORM_ADDRESS`.
6. Steps 5 and later of the runbook: `pilot setup`, `secrets`, `deploy`, `forgejo-tokens`, close SSH and maintenance, `proof`.

**Found on the way:** the images that only the pilot has now install Alpine's fixes at each deployment, and `make scan` still does not cover them. MinIO runs without its web console, which could take a port in use and stop it from starting.

## 2026-12-21: the servers are ordered

- The owner approved the order in this session: 89.98 euro a month without VAT, Helsinki, CPX32 and CPX42. Both servers run since 10:52 UTC, and cost money from then on. Delete protection is on.
- The connection to Hetzner's API broke during `apply`. Both servers existed, but Terraform had marked them as tainted, so the next `apply` would have deleted and ordered them again. `terraform.sh untaint hcloud_server.platform` and `.sandbox`, and a second `apply` that only changed them in place, added the private network and the protection. The plan afterwards: no changes.
- The private network was therefore attached after the first start. If `pilot setup` finds no private address, restart that server once.
- The state is in `~/tada-pilot`, only there. `PLATFORM_ADDRESS`, the VPN key, the heartbeat and the provider's key are filled in.
- **Next:** the owner runs `pilot setup` (step 5 of the runbook) and compares the fingerprints.

## 2026-12-21, later: tada runs on the pilot servers

Shown on the real servers:

- `pilot setup` on both; the VPN from Windows and WSL; SSH to the platform server, and through it to the sandbox server.
- SSH from the internet is closed, on the servers and in the Cloud Firewall; port 22 of both public addresses does not answer.
- `pilot secrets`, `deploy` (8d0a71c) and `forgejo-tokens` passed. 16 services run, the worker reaches Docker with gVisor on the sandbox server.
- The first backup reached the bucket in another location, in 24 seconds. The mail server accepted a test alert, and the heartbeat was sent. The owner has still to confirm that both arrived.

`tada-audit.service` failed once, while MinIO was being replaced, and passed afterwards.

**Open, in this order:** login with GitHub by the owner; remove `sandbox_maintenance` and `apply`, so that the sandbox server has no internet (the alert SandboxServerOpen warns until then); `pilot proof`; the trials of step 7 of the runbook, with market-radar once; a restore on an empty server; a restart of both servers. No real repository before the proof has passed.

## 2026-12-21, afternoon: the proof and the contract passed on the servers

- The owner confirmed: the test mail arrived, the heartbeat is up, Grafana opens, and the login with GitHub gives the role admin.
- `sandbox_maintenance` is removed and applied: the sandbox server has no internet.
- **`pilot proof` passed** on the real server at 11:47 UTC, also with its firewall off: exactly three open ports on the platform server, nothing on its VPN and public address, no way to the internet, no secret in the user data. The result is in /etc/tada/proof there.
- **The contract of the sandboxes passed** over SSH with gVisor, all five tests (TestContract in 224 s; create 2.7 s, a command 0.44 s from the owner's computer over the VPN). The closed server needs `SANDBOX_HOST_CLOSED=1`, which is new: a normal container there reaches neither the host nor the internet, and the test wanted both. Images must be brought there by digest; the server cannot download them.

**Open:** the trial with market-radar, one run (waits for the owner's yes: it puts real code on the server); a restore on an empty server (costs money, ask first); a restart of both servers; alerts for a stopped service and a full disk; changing each secret; an update by the procedure. tada still does not refuse a real repository on a server without a passed proof.

## 2026-12-21, later: market-radar and the restarts

- **market-radar, the single run,** passed on the sandbox server under gVisor (commit 432f1a4): all seven checks, 1,349 tests passed and 1 skipped, as on a workstation. pytest 372 s, peak memory 739 MB with cached files and 569 MB without, 73 processes. The image was sent from the owner's machine (5.6 GB, 227 s) and removed again.
- **Restart of the sandbox server:** back after 37 s, everything runs, still no internet.
- **Restart of the platform server:** back after 43 s, but Prometheus and Alertmanager stayed away, so no alert would have been sent. Two causes, both fixed: `docker compose kill --signal SIGHUP` makes Docker take a container for stopped by hand, and the configuration of Alertmanager is in memory and was made only by `tada-start`. After the fix a second restart brought back all 16 services within a minute. The rehearsal looked at `api` only; now it starts with an empty /run and wants every service.

**Next, agreed with the owner:** the restore on the platform server itself. The owner approved the replacement of the server (below 1 euro), and wants to be there for the fingerprint and WireGuard. Nothing is deleted before that. First a fresh backup, a snapshot of the server, and a look whether CPX32 can be ordered.

2026-12-21, test restore on the real servers: tada-platform was deleted and created again empty, this time as CX33 (back in stock in Helsinki, 21.50 euros a month less; the owner chose it and it stays). 3 minutes of work from deleting to running services: 35 s server, 38 s set-up, 36 s secrets and images, 58 s restore. Users, role, login settings, one test repository (same commit and content) and the audit log with its copy were equal to before; only Temporal's own rows moved on. Afterwards: SSH from the internet closed again, new backup, proof passed (all checks, also with the firewall off), no alert but the heartbeat, snapshot deleted. The private test repository tada-bot/restore-test stays in Forgejo for the next test. Order matters: close SSH with setup before sandbox_maintenance goes off; the runbook says so now.

Merged main with 12.12 [Promotion to GitHub] and 12.14 [Limits and stop switches]. api now needs object storage: own user with read access to artifacts/changes, own network, new secret minio/api, which the installation gets at its next update. integrations is left out on the pilot until there is a GitHub App. Still open here: update by the written procedure, alerts for a stopped service and a full disk on the real servers, changing each secret.

2026-12-21, later: tada-sandbox was replaced too, by a CX43 (the owner chose it; 43 euros a month less). It had no data. Set-up and image took 156 s, the proof passed again (36 checks), no alert but the heartbeat. The market-radar trial was on the CPX42 and was not repeated, so its time on the CX43 is not known. Both servers cost about 25.50 euros a month now, without VAT and backup storage.

2026-12-21, first update by docs/runbooks/update-pilot.md, after PR 50 was merged: 813a542 to 626cbb2, 10 minutes. Backup, Debian on both servers with a restart each, tada with migrations 9 and 10, internet access of tada-sandbox closed again, proof passed (36 checks), data as before, no alert but the heartbeat. Following it to the letter showed a gap: the new secret has to be brought with pilot secrets before deploy. deploy stopped with the message it should, the old version ran on, and pilot secrets finished the update. The runbook is corrected. Still open: alerts for a stopped service and a full disk on the real servers, and changing each secret.

2026-12-21, alerts tried on tada-platform: Grafana stopped and the disk filled to 83 percent at 17:50:53 UTC. ServiceDown fired within 3 minutes and its mail went out within 3.5; DiskFillsUp fired within 6 and its mail within 6.5, neither with a failed delivery. Both cleared within a minute after the undo, and all 16 services run. The owner still has to confirm that the mails arrived. Still open: changing each secret.

2026-12-21: the owner confirmed the mails of the alert test: both alerts were reported as resolved.

2026-12-21, secrets changed on tada-platform by docs/runbooks/change-pilot-secrets.md, with a fresh backup first and no run active: the six database passwords in use, four keys of the object storage, the client secret of Dex, Grafana's password, both Forgejo tokens (old ones deleted), the key for run tokens, the CA with all certificates of Temporal, and the password of the backup (old key removed after a backup with the new one, all data read back). For each, the new value was accepted and the old one refused by the service itself. All services run, data as before. The runbook now says how to bring new certificates and that Temporal and its clients need a restart. Not tried yet: the SSH keys to tada-sandbox (setup needs its internet access for that; both keys were new on the same day through the restore), and the secrets that GitHub, Mistral, Hetzner, the mail provider and the heartbeat service give out.

2026-12-21: both SSH keys from tada-platform to tada-sandbox changed; new ones accepted, old ones refused; the internet access of tada-sandbox was open for 70 seconds. The proof passed again (36 checks).

Acceptance criteria, with evidence from the real servers: 1 ADR-0024, accepted by the owner with the merge of PR 50. 2 Terraform reports no difference, and the proof shows no secret in the user data. 4 No TCP port answers on either public address; only WireGuard's port is open. 6 Restored on an empty server in 3 minutes. 7 Metrics and logs of both servers arrive, and both alerts fired and were mailed. 8 Updated by the runbook. Open: 3, because the proof passed but tada itself does not refuse a real repository before it has; 5, because the secrets of GitHub, Mistral, Hetzner, the mail provider and the heartbeat service were not changed yet.

Hand-over, 2026-12-21: PR 50 and PR 55 are merged. Both servers (CX33 and CX43) run 626cbb2, the proof passed last after the change of the SSH keys, and no alert is active but the heartbeat. Criteria 3 and 5 are open; plan steps 7 to 9 say how. Not confirmed: a login through GitHub since the client secret of Dex was changed. The private test repository tada-bot/restore-test stays in Forgejo for the next restore. The market-radar trial of this task is done and is not to be repeated. Each action that costs money, deletes something or opens access on the servers needs its own yes from the owner; no address of the servers and nothing of the private directory belongs in this repository. Do not connect a real repository before criterion 3 is met.

2026-12-21: the owner tested the login through GitHub after the change of Dex's client secret.

2026-12-21, step 7 of the plan is built, asked for by the owner; nothing on the servers was changed. docker-proxy refuses networks and containers of sandboxes until the record of pilot proof fits the server: it passed, and the kernel, firewall.nft, daemon.json and images.env are the same. pilot setup, pilot deploy, the start of a proof and an open way to the internet delete the record. Only the look at the kernel with tada's own image may start before. The worker asks at the start of a run, and gives it to a person at once with what to do; the same when the server changes during a run. Known gaps, in the runbook: changes by hand on the platform server and in the Cloud Firewall, and env-builder, which the operator starts with the whole Docker. Next, step 8, with the owner's yes for each action: update both servers after the merge, show a refused sandbox on the real server before the proof, run the proof, then tick criterion 3. The record on the server now has no kernel in it, and deploy deletes it anyway.

2026-12-21, step 8 of the plan, with the owner's yes: both servers updated by docs/runbooks/update-pilot.md from 626cbb2 to db1fb7b, in about 15 minutes. Fresh backup (27 s), sandbox_maintenance on, Debian had nothing to upgrade but both servers restarted, no new secret needed, deploy in 2 minutes with all 16 services healthy. On the real sandbox server, before the proof, docker-proxy refused the sandbox network as the worker creates it, and the question at the start of a run, both with: this server has not passed the proof since its last change: there is no record of it; run pilot proof. sandbox_maintenance off, Terraform without difference, pilot proof passed (4 min 50 s, no failure); the record now has the kernel. Afterwards the same network could be created and was removed again. No alert but the heartbeat. Criterion 3 is met. The copy of the audit log is now written in the mode compliance for 365 days (ADR-0027): from now on nobody can delete those objects in MinIO before then. Open: criterion 5, the secrets that GitHub, Mistral, the backup storage, the mail provider and the heartbeat service give out (plan step 9).

2026-12-21, plan step 9 with the owner: the external secrets changed. The owner made new values for github/client_secret (the OAuth app tada pilot), provider_keys/mistral, backup/s3_access_key and s3_secret_key, and HCLOUD_TOKEN in operator.sops.yaml; pilot secrets brought them to the server, no run active. New ones: GitHub accepts the client secret, and the owner logged in through GitHub; model-gateway and Dex hold the new values (compared by hash); a backup with the new S3 key passed; Terraform with the new token shows no difference. Then the owner deleted the old ones at each provider, and each was refused: GitHub incorrect_client_credentials, Mistral 401, Hetzner API 401, Object Storage 403. Not changed, by the owner's choice: alerts/smtp_password and alerts/heartbeat_url. Their way is described in docs/runbooks/change-pilot-secrets.md; nothing restarts for them. The other OAuth app at GitHub belongs to make github-login-test, not to the pilot.

2026-12-22, update by docs/runbooks/update-pilot.md with the owner's yes: both servers from db1fb7b to 4575d6a (the code of 605e9da: TASK-15, TASK-16, TASK-12.13), in about 12 minutes. No run active, fresh backup (20 s), sandbox_maintenance on, Debian had nothing to upgrade but both servers restarted, no new secret, deploy in 52 s with all 16 services up. deploy deleted the record of the proof. sandbox_maintenance off, Terraform without difference, pilot proof passed (36 checks, 4 min 45 s). No alert but the heartbeat.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Both pilot servers of ADR-0005 run tada (CX33 platform, CX43 sandbox, Helsinki, about 25.50 euros a month without VAT and backup storage), created from Terraform and set up as code in deploy/pilot/, with ADR-0024 (Docker Compose on the platform server). Shown on the real servers: nothing reachable from the internet but WireGuard; the proof of ADR-0005, also with the firewall of the sandbox server off; docker-proxy refuses every sandbox until the proof fits the server, shown before and after the proof after an update; a restore on an empty server in 3 minutes; metrics, logs and mailed alerts for a stopped service and a full disk; updates by docs/runbooks/update-pilot.md; every secret of tada changed, and of the external ones GitHub, Mistral, Object Storage and the Hetzner token, each old one refused. By the owner's choice, the SMTP password and the heartbeat URL were not changed; the runbook describes how. Open elsewhere: protected paths (12.16), integrations with a GitHub App (12.20), the security review (12.17).
<!-- SECTION:FINAL_SUMMARY:END -->

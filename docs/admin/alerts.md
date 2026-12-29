# Alerts

What each alert of the pilot of tada (Think, Architect, Develop, Assure) means, and what to do first. The rules are in [alerts.yaml](../../deploy/pilot/platform/config/alerts.yaml).

- **A mail comes** when an alert begins, every 12 hours while it lasts, and when it is over.
- **All commands here only read,** except where it says so. They need the VPN, a checkout of this repository, and once in your terminal:

  ```bash
  export PILOT_DIR=~/tada-pilot
  ```

- `<server>` is `platform` or `sandbox`, as in the mail. Grafana is at `http://10.78.0.1:3002`.

*These commands were put together on 2026-12-23 from the scripts of the pilot, and not tried on the servers. The runbooks that they lead to say what was tried.*

## How urgent

| | Alerts |
| --- | --- |
| **At once** | [ProtectionDiffers](#protectiondiffers), [RulesetChanged](#rulesetchanged) if it was not you, [DefinitionsChanged](#definitionschanged), [DefinitionsRefused](#definitionsrefused) if it was not you, [ServerDown](#serverdown), [TunnelDown](#tunneldown), no message from the [Heartbeat](#heartbeat) |
| **Today** | [DefinitionsUnusable](#definitionsunusable), [ServiceDown](#servicedown), [UnitFailed](#unitfailed), [DiskFillsUp](#diskfillsup), [MemoryLow](#memorylow), [BackupOld](#backupold), [AuditLogNotCopied](#auditlognotcopied), [SandboxServerOpen](#sandboxserveropen), [RepositoryPaused](#repositorypaused), [ToolBlocked](#toolblocked), [GitHubUnusable](#githubunusable), and those that end in "Unknown" or "Old": nobody sees then whether something is wrong |
| **This week** | [CertificateEnds](#certificateends), [ClockWrong](#clockwrong) |

If you do not understand what happens and runs are active, [stop everything](../runbooks/stop-runs.md) first. Waiting costs little.

## Servers

### Heartbeat

This one always fires, every 5 minutes, to a service outside. **Something is wrong when that service tells you that the heartbeat stopped:** then nothing on the platform server can warn you any more. Go on as for [ServerDown](#serverdown). If the server answers, look at the mail and alert services:

```bash
deploy/pilot/pilot ssh platform "docker ps --all --format '{{.Names}}  {{.Status}}'"
```

### ServerDown

The server does not answer for 3 minutes.

1. Try to reach it: `deploy/pilot/pilot ssh <server> uptime`. The way to `sandbox` leads through `platform`.
2. If it does not answer, look in the Hetzner Console: is it on, and what does its console show? Hetzner's status page tells about faults in the data centre.
3. Restart it there. The services start by themselves. After another kernel, run `pilot proof`.
4. If the platform server is lost, [restore it](../runbooks/restore-pilot.md). The sandbox server has no data: create it again.

### TunnelDown

The encrypted tunnel between the two servers does not work for more than 7 minutes. **No run can work,** and `ServerDown` for the sandbox server comes too, because its metrics go through the tunnel. The way of `pilot ssh` does not need it.

1. Does the sandbox server run? `deploy/pilot/pilot ssh sandbox uptime`. If not, go on as for [ServerDown](#serverdown): the tunnel comes back with the server.
2. Look at both ends. Each must show the other as `peer`, and a `latest handshake` of the last minutes:

```bash
deploy/pilot/pilot ssh platform "systemctl is-active wg-quick@wg-servers; wg show wg-servers"
```

```bash
deploy/pilot/pilot ssh sandbox "systemctl is-active wg-quick@wg-servers; wg show wg-servers"
```

3. With no active run, connect them again, which changes something: `deploy/pilot/pilot tunnel`. If a key may be known to somebody, `pilot tunnel new`.
4. Then `deploy/pilot/pilot proof`. Until it has passed, no sandbox starts.

### ServiceDown

A container does not run or is not healthy for 2 minutes. The mail names the service. A backup stops some for a short time, which is normal.

```bash
deploy/pilot/pilot ssh <server> docker logs --tail 50 tada-<service>-1
```

- **After an update:** [go back or repair it](../runbooks/update-pilot.md#when-something-is-wrong).
- **It ran out of memory:** see [MemoryLow](#memorylow).
- **To start all services again,** which changes something: `deploy/pilot/pilot ssh <server> tada-start`.

### UnitFailed

A service of the operating system failed. The mail has its name.

```bash
deploy/pilot/pilot ssh <server> journalctl --unit <name> --lines 50 --no-pager
```

`tada-backup.service` is the backup: see [BackupOld](#backupold). `tada-protection`, `tada-github`, `tada-audit` and `tada-attention` are the checks behind the alerts of [the git hosts](#git-hosts), the [audit log](#backup-and-audit-log) and [the work of tada](#work-of-tada). The alert ends when the unit has run well again.

### MetricsOld

For 10 minutes nobody knows which services run. `ServiceDown` cannot fire during that time.

```bash
deploy/pilot/pilot ssh <server> "systemctl status tada-metrics.timer tada-metrics.service --no-pager; df -h /"
```

A full disk is a likely reason. If only the sandbox server is missing, the platform may not reach it: see [ServerDown](#serverdown).

### DiskFillsUp

Less than 20 % is free. The mail names the place.

```bash
deploy/pilot/pilot ssh <server> "df -h; docker system df"
```

- **Old images** of tada stay after each update, and are the usual reason. `docker image prune` deletes only those without a name. **Keep the images of the version before,** because the way back from an update needs them.
- **On the platform server,** also look at logs, metrics and the object storage. [Their limits](../limits/README.md#logs-pilot) say how large they can get.
- **Never delete a volume of Docker.** The volumes hold the databases and repositories.

### MemoryLow

Less than 8 % is free for 5 minutes. The system soon ends a process.

```bash
deploy/pilot/pilot ssh <server> "free -h; docker stats --no-stream"
```

- **On the sandbox server,** files of a run are in memory too. [The limits of a sandbox](../limits/README.md#memory-processes-and-disk-of-a-sandbox) say what a run may use. tada starts a sandbox only when all of them fit, but it does not count what a person starts there, such as `env-builder`. If it goes on, let [fewer runs](../runbooks/stop-runs.md#change-a-limit) work at once. `/etc/tada/memory-log` names each container that the kernel ended: `own` at its own limit, `server` because nothing was left. In Prometheus, `tada_sandbox_memory_peak_bytes` has the most that each sandbox used.
- **On the platform server,** find the service that grew, and read its log before you restart it.

### ClockWrong

The clock is wrong by more than 30 seconds. Tokens and certificates then fail in confusing ways.

- **The sandbox server** can ask for the time only while it is open to the internet. Do the [weekly update](../runbooks/update-pilot.md), or only its first and last step.
- **The platform server** asks all the time, so something is broken: `deploy/pilot/pilot ssh platform timedatectl`.

### SandboxServerOpen

The sandbox server reaches the internet for 2 hours. It is open only during maintenance. **No sandbox starts in the meantime.**

- **You are working on it:** finish, and [close it](../runbooks/update-pilot.md#5-close-and-check).
- **You are not:** somebody or something opened it. Close it in the same way, find out who changed the firewall at Hetzner, and only then run the proof.

## Backup and audit log

### BackupOld

No backup has succeeded for 26 hours. The backup runs each night at 02:30 UTC.

```bash
deploy/pilot/pilot ssh platform journalctl --unit tada-backup --lines 50 --no-pager
```

| It says | Then |
| --- | --- |
| `cannot use the storage for backups` | The bucket is gone, the keys are wrong, or Hetzner's storage is down. Keys: [`backup/s3_*`](../runbooks/change-pilot-secrets.md#what-each-one-needs) |
| Something about a lock of restic | A backup was interrupted. `systemctl is-active tada-backup.service` on the server says `activating` while one still runs. Do nothing about the lock then |
| Nothing from last night | The timer did not run: `systemctl list-timers tada-backup.timer` on the server |

When the reason is gone and none runs, make one now. **This stops five services for about a minute:**

```bash
deploy/pilot/pilot ssh platform systemctl start tada-backup.service
```

### AuditLogNotCopied

The newest entries of the audit log were not copied for 10 minutes. Until they are, a change in the database could stay unnoticed. Look at the log of `audit-copier` as for [ServiceDown](#servicedown), then [compare the copy](../runbooks/check-audit-log.md).

### AuditLogUnknown

The check itself does not run, so nobody knows. `deploy/pilot/pilot ssh platform systemctl list-timers tada-audit.timer` shows whether it is planned. Then [compare the copy](../runbooks/check-audit-log.md).

## Certificates

### CertificateEnds

The certificates for Temporal end within three weeks. After that, no run can go on. [Make new ones and bring them to the server](../runbooks/change-pilot-secrets.md#certificates-for-temporal).

## Git hosts

### ProtectionDiffers

A rule on Forgejo or GitHub is not as it should be. These rules stop an agent that changes a protected path, so this is a hole. **First stop the runs on that repository,** then follow [the runbook](../runbooks/protected-paths.md).

### RulesetChanged

Somebody changed a ruleset on GitHub in the last 24 hours. If it was not you, treat it as [ProtectionDiffers](#protectiondiffers) and find out who it was. It ends by itself after a day.

### ProtectionUnknown

No check of the rules has passed for an hour. [The runbook](../runbooks/protected-paths.md#when-protectionunknown-fires) has the reasons, often a token that has ended.

### GitHubUnusable

`integrations` cannot use GitHub. Approved changes wait, and nothing is lost. [The runbook](../runbooks/github-app.md#when-githubunusable-or-githubunknown-fires) says what each message means.

### GitHubUnknown

The check of GitHub itself does not run. See [the same runbook](../runbooks/github-app.md#when-githubunusable-or-githubunknown-fires).

## Work of tada

Here tada did something itself, and waits for a person. These mails have only fixed sentences, the name of a repository or an MCP server, and a number. The rest can be text of an agent or a stranger, so read it with `tada`, and do not follow a link in it. tada looks every 2 minutes.

### RepositoryPaused

tada paused a repository, because several runs in a row failed. A pause because of an unusual cost is from an older version of tada, and lasts until you end it. No run begins there, and no pull request opens. Runs that work go on. A pause that a person made sends no mail, whether of a repository or of [a single run](../guide/runs.md#pause-and-go-on).

1. `tada status` shows the reason, with the run that led to it.
2. Look at that run and repair the cause, as in [the runbook](../runbooks/stop-runs.md#when-tada-paused-a-repository-itself).
3. End the pause. You need the role admin:

```bash
tada resume repository <owner/name> "why"
```

The mail that it is over comes a few minutes later.

### ToolBlocked

An MCP server changed the name, description or schema of a tool that a person had approved, or withdrew it. No run can use the tool, and runs go on without it. The new text may try to give orders to agents ([T05](../threat-model.md#t05-mcp-tool-description-injection)). A tool that a person blocked sends no mail. The only MCP server of the pilot is `backlog`. A new version of tada can change its tools; compare the text then too.

1. `tada tools` lists the tools of the server that the mail names, and which of them runs cannot use.
2. `tada tools show <server>/<tool>` shows the new text next to the approved one. If you did not expect the change, ask whoever runs the server.
3. Approve the new text, or take the approval away. Either ends the alert. You need the role admin:

```bash
tada tools approve <server>/<tool> <sha256>
```

```bash
tada tools block <server>/<tool> "why"
```

If the server has the tool under a new name, block the old one, and approve the new one.

### DefinitionsRefused

Somebody pushed a tag `v<number>` to `platform-config` that tada did not take. Often the owner made a mistake while signing. **If it was not the owner, somebody else can push tags there** ([T17](../threat-model.md#t17-tampering-with-definitions-gates-or-eval-cases)). Nothing changed for the runs: a refused version is not stored. The mail does not name the tag, because whoever made it chose its name. This shows it, with the reason:

```bash
deploy/pilot/pilot ssh platform "docker logs --since 24h tada-orchestrator-worker-1 2>&1 | grep 'definitions:' | sort | uniq -c"
```

[The runbook](../runbooks/platform-config.md#a-version-was-refused) says what to do for each reason. The alert ends when the tag is deleted, or when the version is good.

### DefinitionsChanged

A version of the definitions in Postgres is not what the owner signed. **If it is the newest one, no run begins until this is repaired;** if it is an older one, only the runs that follow it stop. Look first whether a line is missing in `definition-signers`. If not, somebody wrote to the database: go on with [the runbook](../runbooks/platform-config.md#a-run-says-that-a-version-is-not-what-the-owner-signed).

### DefinitionsUnusable

For 15 minutes, there was no version of the definitions that this tada can follow. **No run begins, and released items wait in the queue.** Runs that have begun go on. Usually tada was updated and the owner has not signed the definitions that belong to it. This says what is wrong, and [the runbook](../runbooks/platform-config.md#no-run-begins) what to do:

```bash
deploy/pilot/pilot ssh platform docker exec tada-orchestrator-worker-1 orchestrator-worker definitions
```

### DefinitionsUnknown

For 30 minutes, nobody could compare the definitions with what the owner signed. Runs go on with the newest version in Postgres. Until version 1 is signed for the first time, this is normal. Otherwise Forgejo or `orchestrator-worker` does not answer, `platform-config` is gone, or `definition-signers` is missing on the server. This says which:

```bash
deploy/pilot/pilot ssh platform docker exec tada-orchestrator-worker-1 orchestrator-worker definitions
```

### AttentionUnknown

For 30 minutes, nobody knows whether a repository is paused or a tool is blocked. An alert that has begun goes on until somebody knows. Often `orchestrator-worker` does not run: see [ServiceDown](#servicedown). Otherwise:

```bash
deploy/pilot/pilot ssh platform "systemctl list-timers tada-attention.timer; journalctl --unit tada-attention --lines 20 --no-pager"
```

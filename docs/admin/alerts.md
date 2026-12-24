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
| **At once** | [ProtectionDiffers](#protectiondiffers), [RulesetChanged](#rulesetchanged) if it was not you, [ServerDown](#serverdown), no message from the [Heartbeat](#heartbeat) |
| **Today** | [ServiceDown](#servicedown), [UnitFailed](#unitfailed), [DiskFillsUp](#diskfillsup), [MemoryLow](#memorylow), [BackupOld](#backupold), [AuditLogNotCopied](#auditlognotcopied), [SandboxServerOpen](#sandboxserveropen), [GitHubUnusable](#githubunusable), and those that end in "Unknown" or "Old": nobody sees then whether something is wrong |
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

`tada-backup.service` is the backup: see [BackupOld](#backupold). `tada-protection`, `tada-github` and `tada-audit` are the checks behind the alerts of [the git hosts](#git-hosts) and the [audit log](#backup-and-audit-log). The alert ends when the unit has run well again.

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

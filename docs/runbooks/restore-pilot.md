# Restore the pilot on an empty server

[Contents for administrators](../admin/README.md)

For tada (Think, Architect, Develop, Assure): what the server administrator does when the platform server is lost or broken. The sandbox server has nothing to restore: create it again, run `pilot setup` and `pilot deploy`, close it, and run `pilot proof`.

## What is in a backup

Every night at 02:30 UTC, encrypted on the server, to object storage in another project of Hetzner. Kept: 14 daily, 8 weekly and 6 monthly ones.

| In the backup | Not in it |
| --- | --- |
| All databases: tada, Temporal, Forgejo, Dex | The secrets: they are in `secrets.sops.yaml` |
| Repositories and attachments of Forgejo | tada's images: built again from the commit |
| Object storage: artifacts, and the copy of the audit log | Logs, metrics, cached packages |
| | Transcripts and recordings of runs, which must not outlive [their 30 days](../adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md). After a restore, `tada transcript` finds nothing for older runs |

You can lose up to a day of work. The merged pull requests are on GitHub in any case.

**You need three things,** and without one of them there is no restore: your private directory with `secrets.sops.yaml`, your `operator.age.key`, and the bucket.

## Restore

1. **Stop the old server if it still runs,** so that two platforms do not work with the same sandboxes and GitHub: `pilot ssh platform poweroff`.
2. Create a new one. Protection must be off for that: `protect = false` in `terraform.tfvars`, `apply`, then `apply -replace=hcloud_server.platform`, and then protection on again. The sandbox server gets the keys of the new one, so set `sandbox_maintenance = true` too. Open `bootstrap_ssh_from` and `BOOTSTRAP_SSH_FROM` as in [set-up-pilot.md](set-up-pilot.md#5-set-them-up), and put the new address in `pilot.env`.
3. Remove the line `tada-platform` from `known_hosts` in your private directory. Set the server up, and bring secrets and images, **without starting the services**. Check out the commit that ran before, so that the database fits:

```bash
export PILOT_DIR=~/tada-pilot && deploy/pilot/pilot setup && deploy/pilot/pilot secrets && TADA_NO_START=1 deploy/pilot/pilot deploy
```

4. Restore. It refuses a server that has data already:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform tada-restore
```

5. Give your VPN the new public key, which `setup` printed, and the new address if it changed. Then close the way in again as in the set-up, **and only after that** remove `sandbox_maintenance = true` and run `apply`: `setup` needs the internet on both servers.
6. Make a backup, so that the alert for an old one stays quiet: `pilot ssh platform tada-backup`.
7. Compare the audit log with its copy. Both are from the same moment, because the backup stops `audit-copier` too, so there must be no difference:

```bash
PILOT_DIR=~/tada-pilot deploy/pilot/pilot ssh platform docker exec tada-audit-copier-1 audit-copier verify
```

8. Run `pilot proof`. It takes 5 minutes, and no sandbox starts before it has passed.

It prints the time for each part. An older state: `tada-restore <id>`, with the id from `restic snapshots`.

## Times

| Date | Where | Data | From empty server to running services |
| --- | --- | --- | --- |
| 2026-12-20 | The rehearsal: containers on a workstation | Almost none | 1.5 minutes, with the images already there |
| 2026-12-21 | The real platform server, replaced by an empty CX33 | 0.8 MB: 2 users of Forgejo, 1 repository, 2 entries in the audit log | **3 minutes:** 35 s for the new server, 40 s to set it up, 35 s for secrets and images (built before, on the workstation), 1 minute for the restore. Comparing the fingerprint and changing the VPN come on top |

## Try it twice a year

A third server beside the pilot would work on the same GitHub and sandboxes as the real one, so try it with the platform server itself, when no run is active. The first time was on 2026-12-21, before a real repository came in.

1. `pilot ssh platform tada-backup`
2. `pilot ssh platform poweroff`, then make a snapshot of the server in Hetzner's console. It is your way back, and it has the server's age key, so every secret: delete it when you are done.
3. Do the steps above from step 2, and add a line to the table.

To see that everything came back, compare the number of rows per table and the content of one repository with before, such as `mstarch-dk/tada-rehearsal`, which stays on the pilot for this with the data level `none`. The rows of Temporal differ a little, because it works on while you count. A snapshot of a server with a larger disk does not fit on a type with a smaller one.

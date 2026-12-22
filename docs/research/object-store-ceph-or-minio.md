# Ceph or MinIO as object store

Decision paper of 2026-12-22 on whether tada (Think, Architect, Develop, Assure) should target Ceph, through its S3 interface (the RADOS Gateway, RGW), instead of MinIO. Nothing in code, images, charts or servers was changed for it.

**What is decided, and what is not:**

- **Decided by the owner on 2026-12-22:** [phase 1](#phase-1-the-new-image-name), the move from `pgsty/minio` to `pgsty/silo`. It is done in a change of its own, and replaces the proposed task for GHSA-6gx8-r37x-4vw8.
- **Still a proposal:** everything else, so S3 as the contract, no Ceph for now, and Hetzner Object Storage as the target for staging and production.

## Recommendation

**Do not target Ceph. Target the S3 calls that tada really makes, and choose the store for each environment:**

| Environment | Store | Change from today |
| --- | --- | --- |
| Local, kind, pilot | The MinIO fork that we already use, under its new name `pgsty/silo` | **Yes, decided.** Our image name stopped getting releases in August |
| Staging, production, a later cluster | Hetzner Object Storage, as [environments.md](../environments.md) already plans | Prove it first: one call of tada does not work there today |
| An operator who already runs Ceph | Their RGW, version 20 (Tentacle) or later | Allowed once it passes the same test. tada does not ship or operate Ceph |

Why:

1. **The most urgent problem is the image name, not MinIO.** `pgsty/minio` was renamed to `pgsty/silo` on 2026-08-06. We pin the last release under the old name, so `make updates` cannot see the nine later ones. The new image has no critical finding, against 15 different ones in ours, and passes tada's two storage test suites unchanged.
2. **Those releases also fix flaws in object lock,** which protects the copy of the audit log ([T28](../threat-model.md#t28-tampering-with-the-audit-log)). `make scan` cannot report them. Whether they matter with tada's set-up is not tested ([below](#vulnerabilities)).
3. **Ceph does not fit one server.** Its minimum is about 3.5 GiB of memory before the gateway, for data that is a few megabytes. The pilot's platform server has 8 GB for everything. MinIO uses about 90 MiB locally.
4. **We get Ceph without operating it.** Hetzner says that it stores the objects in a Ceph cluster.

The weak point of this advice is that one person makes almost all changes to the fork. That is why the plan makes the store replaceable, and proves it with a test against a second one.

## What tada needs

Read in the repository at `4947cfb`.

### What is stored

| Bucket | Contents | Kept | Written by | Read by |
| --- | --- | --- | --- | --- |
| `artifacts` | Patches, gate results and reports, evidence for the approver | 180 days after the last use | `orchestrator-worker` | `orchestrator-worker`; `api`, only `changes/` |
| `recorded-activities` | Events of agents; with the mode `record` also requests to models and answers. **Can hold private code and missed secrets** | 30 days | `orchestrator-worker`, `model-gateway` | `model-gateway` |
| `audit-log` | Copies of the audit log, at most 500 events per object | Locked: 365 days on the pilot, 30 locally | `audit-copier` | `audit-copier` |
| `transcripts`, `snapshots` | Nothing. Made by `buckets.sh`, but no service uses them. Snapshots of environments are images ([ADR-0022](../adr/0022-environment-snapshots-are-images-with-one-unopened-archive.md)) | – | – | – |

- **Size: very small.** 16 MB in the local stack. The whole backup of the pilot was 0.8 MB on 2026-12-21 ([restore-pilot.md](../runbooks/restore-pilot.md)). A patch is at most 20 MB, and the largest object that the code reads back is 512 MB.
- **Access:** a user for each service, with rights in [buckets.sh](../../deploy/helm/tada-deps/charts/minio/files/buckets.sh). Only `orchestrator-worker` may delete. No sandbox and no person reaches the store, except the administrator on the server.

### Which S3 features are used

| Feature | Used | Where |
| --- | --- | --- |
| Put, get, list, delete one object; path-style addresses; Signature V4 | Yes | All services |
| **Object lock with a default retention** | Yes, needed | `audit-log`. `audit-copier` refuses a bucket without it |
| Versioning | Only as part of object lock. The other buckets must not have it ([ADR-0027](../adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md)) | `audit-log` |
| **Write only if the key is new** (`If-None-Match: *`) | Yes | `audit-copier`, so that two copiers cannot write two different copies |
| List versions, read one version | Yes | `audit-copier` |
| Rights per user, down to the start of a key | Yes | `buckets.sh`, through **MinIO's own admin interface**, not S3 |
| Lifecycle rules | No, rejected in ADR-0027 | – |
| Presigned URLs, multipart, notifications, replication, encryption by the store, TLS to the store | No | – |

So the Go code is portable. What ties tada to MinIO is around it: `buckets.sh`, [audit.sh](../../deploy/pilot/platform/audit.sh), health checks, the backup of the volume, and test harnesses. The region `us-east-1` and the bucket names are constants, which Hetzner does not allow for.

## Evidence

### Project health

| | MinIO, upstream | The fork: SILO, before `pgsty/minio` | Ceph |
| --- | --- | --- | --- |
| State | **Ended.** Archived; "maintenance mode" since 2025-12-03, last commit 2026-02-12 | Active. 9 releases since our pin, the newest of 2026-12-16 | Active. 20.2.6 and 21.2.2 of 2026-12-21 |
| Who | – | Ruohang Feng, author of Pigsty, a Postgres distribution. **About 1,300 of some 1,370 commits since February** | Many: 23 different authors in the newest 100 commits |
| Licence | AGPL-3.0 | AGPL-3.0, no contributor agreement | Mostly LGPL-2.1 or LGPL-3. Rook: Apache-2.0 |
| Promise | None | A release at least every quarter, an advisory for each fix, never another licence | Tentacle until about 2027-06, Umbrella until about 2028-06 |

- **Why tada uses the fork:** MinIO stopped publishing images of its community edition. The reason is written in the chart and the compose file.
- **The rename:** the README of the fork says "On 2026-08-06, `pgsty/minio` became `pgsty/silo`". The old name on Docker Hub got nothing after 2026-08-04. The fork says that it does not redirect.
- AGPL has no effect on tada's own code here: tada talks to an unchanged program over the network. This is my reading, not legal advice.

### Vulnerabilities

The same scanner as `make scan` (grype 0.124.0, database of 2026-12-22), on `linux/amd64`:

| Image | Compressed | All findings | Critical, each with a fix | High with a fix |
| --- | --- | --- | --- | --- |
| `pgsty/minio` 2026-08-04, **pinned now** | 54 MB | 251 | **18**, of 15 different flaws | 108 |
| `pgsty/silo` 2026-12-07 | 61 MB | 55 | **0** | 16 |
| `pgsty/silo` 2026-12-07, without shell and tools | 39 MB | 7 | **0** | 5 |
| `quay.io/ceph/ceph` v20.2.6, one day old | 545 MB | 2,027 | 1, in a Python package | 67 |

- **An update of Ceph is a larger job.** Its image is ten times the size and holds a whole Linux with Python. The project releases about every 4 to 10 weeks, and daemons are updated in a fixed order.
- **GHSA-6gx8-r37x-4vw8** (published 2026-08-28, fixed in grpc-gateway 2.29.0) is in `mcli`, the client in our image. The server already has 2.29.0. The flaw is in a server for gRPC, which a client does not run, so it probably cannot be reached. It is gone in the new image.
- **`deploy/accepted-vulnerabilities.txt` has 15 lines for this image,** more than for any other. The scan of the new image reports none of them, so the lines can go. The file says "this is its newest release", which is no longer true, and that only `orchestrator-worker` reaches MinIO on the pilot; `api` and `audit-copier` do too.

**Flaws that the scanner does not know.** The fork publishes some under its own numbers, so a green scan says nothing about them. Several that were fixed after our pin concern object lock and the rights to delete.

The most serious one is SN-2026-020, fixed on 2026-11-12. Its advisory ties the permanent deletion of a locked object to the right `s3:DeleteObjectVersion`. `buckets.sh` gives that right to no service. For the ordinary right `s3:DeleteObject`, the advisory describes a lesser effect. **None of this was tested on tada's set-up,** and one advisory alone does not settle it. So this is a reason to update, and not a finding that the copy of the audit log can be deleted.

**Ceph has such flaws too.** Its project lists two high ones in RGW on 2026-08-19: CVE-2026-54330 (more rights through signed headers) and CVE-2026-39944 (from a temporary token to administrator of RGW). They have CVE numbers, so scanners can find them.

### Do the features work?

| Feature | SILO 2026-12-07 | Ceph RGW 20 | Hetzner Object Storage |
| --- | --- | --- | --- |
| Put, get, list, delete | **Tested** | Documented | Documented |
| Object lock, default retention, both modes | **Tested** with `governance` | Documented | Documented |
| **Only if the key is new,** in a bucket with versions | **Tested** | In the code since 20, not in 19. Two fixes for races and comparison are still open | **"Not supported"** |
| Rights per service, by the start of a key | **Tested**, `buckets.sh` unchanged | Accounts with policies for users, since 19. Another tool than `buckets.sh` | Bucket policies per access key. A key opens every bucket of its project until a policy forbids it |
| Encryption at rest | Possible, with a key service | Possible, also below RGW | Only with a key that the client sends |
| Log of accesses | Possible | Possible | "Logging: not supported" |

"Tested" means that `internal/auditlog` and `internal/recordeddata` passed against `pgsty/silo` in throwaway containers on 2026-12-22, each in under 2 seconds.

**The gap at Hetzner matters most,** because [environments.md](../environments.md) names it for staging and production. The bucket `audit-log` always has versions, and `audit-copier` always sends the condition. What Hetzner does then is not documented:

- It refuses: nothing is copied, and promotion loses its write-once copy.
- It ignores the condition: two copiers at once could write two versions of a copy. `verify` reads the first and reports the second, so it would be noticed, not prevented.

## Comparison

| | MinIO fork (SILO) | Ceph with RGW |
| --- | --- | --- |
| **On one Compose server** | One container, about 90 MiB | At least a monitor, a manager, a storage daemon and the gateway. Rook's minimum is 1 + 0.5 + 2 GiB without the gateway; Ceph's own advice is 5 GB for a monitor and 4 GB for a storage daemon. I found no official way with Compose: `cephadm` manages the containers itself, through systemd. Ceph calls a cluster on one host "generally not suitable for production" |
| **Local and kind** | Starts in seconds | Needs a raw disk or partition for each storage daemon, which kind does not have. [ADR-0013](../adr/0013-four-test-tiers-with-the-inner-loop-on-one-machine.md) wants a start in under 2 minutes and about 8 GB for the whole stack |
| **In a cluster** | One instance, or several with their own set-up | **Its strength.** Rook is mature. A sensible minimum is 3 nodes, 3 monitors and 3 storage daemons, on disks of 1 TiB or more |
| **Survives the loss of a server** | Not in our set-up | Yes, from 3 nodes |
| **Backup** | Copy of the volume, as today | No copy of files. Through S3, or a second cluster. Restoring means building a cluster first |
| **Restore on an empty server** | 3 minutes, measured on 2026-12-21 | Not measured. A new cluster comes first |
| **Credentials** | A user for each service, set at each start | Equally good, but new scripts |
| **Knowledge needed** | Little | Much: placement of data, quorum, recovery, order of upgrades. One person operates tada |
| **Risk that the project ends** | **High**, one maintainer | Low |

### Cost of moving to Ceph

| Part | What changes |
| --- | --- |
| Go code | Almost nothing for RGW 20 |
| Set-up of users and buckets | `buckets.sh` again for RGW, and `audit.sh`, which uses MinIO's client |
| Images and tests | A second store in compose, kind, the pilot, and 5 test harnesses |
| Pilot | Backup and restore anew, and a larger server. The data itself is copied in seconds |
| Audit log | A copy through S3 gets new versions, and its 365 days begin again. Keep the old volume until they are over |
| Rollback | Simple while the old volume exists. Afterwards the same work backwards |

### The three ways to answer

- **One store everywhere:** good for tests, but Ceph is too heavy for the small environments, and MinIO on one node is too weak for production.
- **MinIO now, Ceph as the target for clusters:** the best form of a move to Ceph. It still makes one person operate a storage cluster for megabytes, while the plan has a managed service at about 6.49 € a month, which the pilot already pays for its backups.
- **An S3 contract, and the operator chooses:** recommended, with one condition. A contract that nobody runs against a second store is only a hope, as the gap at Hetzner shows.

## What would change the recommendation

Choose **Ceph, with Rook,** when a cluster outside a developer's machine exists and one of these is true:

- Data may not be with a provider, so Hetzner Object Storage is out.
- The cluster needs Ceph anyway, for volumes that follow a pod.
- More than about 1 TB, or the store must survive the loss of a server and may not be managed.

And a second person can operate it.

**Leave the fork** when it has no release for a quarter, does not fix a critical flaw within 2 weeks, or changes its licence or format.

**Doubt Hetzner** when the test in phase 2 shows that rights per service or object lock do not hold.

### Alternatives if neither fits

Named only, not compared. Both had commits on 2026-12-22 and use Apache-2.0. Whether they have object lock and conditional writes as tada needs them is not checked.

- **[SeaweedFS](https://github.com/seaweedfs/seaweedfs):** a store of its own, from one server to many.
- **[Versity Gateway](https://github.com/versity/versitygw):** S3 in front of an ordinary file system. Probably the smallest replacement on one server.

## Plan

Only phase 1 is decided. The effort assumes that an agent session does the work, as in the tasks so far. It is an estimate, not measured. The test suites take most of the time, not the changes. Your part is separate.

### Phase 1: the new image name

**Decided on 2026-12-22, and done in a change of its own.** It replaces the proposed task for GHSA-6gx8-r37x-4vw8. The list is what this study would include:

1. Replace the image in the two compose files, the chart, `deploy/pilot-images.txt` and `deploy/pilot/test/run.sh`, and the name in the harnesses that search for `pgsty/minio`. Take the standard image: `buckets.sh` and the health check need its shell, `mc` and `curl`. 2026-12-07 is tested here; 2026-12-16 is less than 7 days old and changes how listings work.
2. Remove the accepted findings that are gone. Correct the comment there and the row for `minio` in [services.md](../architecture/services.md).
3. Extend the tests of the rights in object storage: no service can remove a locked copy, with any kind of request to delete.
4. Run what [supply-chain.md](../supply-chain.md) asks for: `make scan dev-e2e`, then `make kind-deps kind-deps-check kind-e2e`, and `make pilot-test`.
5. On the pilot: make a backup, stop the store and copy its volume, deploy, then run `audit-copier verify`.

- **Effort:** about 10 files. Under an hour for an agent, mostly waiting for tests. You: merge, and approve the deployment, which stops tada for a few minutes.
- **Rollback:** the old image **with the copy of the volume**. The fork does not promise that an old version reads what a new one wrote. Events since then are copied again from the database.

### Phase 2: the contract, and a proof at Hetzner

**Before staging, or before the audit log gets a bucket outside the server.**

1. Write down the calls in the table above as one test that runs against any S3 address, with the rights of each service.
2. Run it against SILO, and against a bucket at Hetzner in a project of its own. Use the mode `governance` with one day there, because nobody can empty a bucket with `compliance` early.
3. Decide what `audit-copier` does without the conditional write. Two candidates: a lock in Postgres, so that only one copier writes; or read before writing, and rely on `verify`.
4. Make the region and the bucket names configurable.
5. Write the bucket policies for Hetzner.

- **Effort:** one to two hours for an agent. You: a project and keys at Hetzner, and a decision on step 3.
- **Rollback:** none needed. MinIO stays the default.

### Phase 3: the store for a cluster

**When the condition of [ADR-0012](../adr/0012-mvp-infrastructure-cut-list-and-growth-path.md) for Kubernetes is met.** Take Hetzner if phase 2 passed. Otherwise compare Rook again, with the conditions above, and run the contract test against RGW 20 or later.

- **Effort for Hetzner:** an hour or two for an agent, and copying the data. For Rook: not estimated. The set-up is the small part, and the operation the large one.
- **Rollback:** both stores exist until `verify` passes on the new one; then the address changes back with a setting.

### Tasks I would propose

This study created none. The move of phase 1 is under way already.

1. **Notice when an image is renamed or gets no releases** – `make updates` was silent for four months. For example, warn when the newest release of an image is older than 90 days, and read the advisories of the fork in the weekly round.
2. **S3 contract test, and the audit copy without conditional writes** – phase 2.
3. **Configurable region and bucket names** – phase 2. [environments.md](../environments.md) lists it as open already.
4. **Remove the unused buckets `transcripts` and `snapshots`** – small.

An ADR should follow the decision on the rest: "S3 is the contract; MinIO's fork on one server, a managed store elsewhere".

## Verified and assumed

**Verified on 2026-12-22**

- The use of S3 in tada, by reading code, charts, scripts and tests.
- Dates, licences, commits and releases, from the interfaces of GitHub, Docker Hub and Quay.
- The scans, and tada's two storage suites against `pgsty/silo` 2026-12-07.
- The advisories of the fork, SN-2026-020 in full and the others in its list.
- That RGW 20 and 21 read `If-None-Match` for a write and RGW 19 does not, and the list of what Hetzner does not support, both at the source.

**Assumed or not tested**

- Whether the flaws in object lock have an effect on tada.
- That an existing volume of ours works with the new image. The fork documents it; the two suites start with an empty store. `make dev-e2e`, `kind-e2e` and `pilot-test` did not run.
- Everything about Ceph in operation: no cluster was started. The memory is from documents.
- That tada passes on RGW, and what Hetzner does with the condition.
- The pilot's data: from the runbook, not from the servers.
- The efforts, and how long the fork will be maintained.

## Sources

Read on 2026-12-22. The date is that of the source, where it has one.

| Source | Date |
| --- | --- |
| [minio/minio](https://github.com/minio/minio), archived | Last commit 2026-02-12 |
| [pgsty/silo](https://github.com/pgsty/silo): README and [releases](https://github.com/pgsty/silo/releases) | 2026-12-16 |
| [Security advisories of the fork](https://silo.pgsty.com/about/security-advisories/), [SN-2026-020](https://silo.pgsty.com/blog/security/20261110-bulk-delete-path-traversal/) | 2026-11-10 |
| [Migration to SILO](https://silo.pgsty.com/compatibility/migration/) | No date |
| Docker Hub: [pgsty/minio](https://hub.docker.com/r/pgsty/minio), [pgsty/silo](https://hub.docker.com/r/pgsty/silo) | 2026-08-04, 2026-12-15 |
| [GHSA-6gx8-r37x-4vw8](https://github.com/advisories/GHSA-6gx8-r37x-4vw8) | 2026-08-28, updated 2026-12-21 |
| Ceph: [releases](https://docs.ceph.com/en/latest/releases/), [CVEs](https://docs.ceph.com/en/latest/security/cves/) | 2026-12-21, 2026-08-19 |
| Ceph 20: [S3](https://docs.ceph.com/en/tentacle/radosgw/s3/), [accounts](https://docs.ceph.com/en/tentacle/radosgw/account/), [hardware](https://docs.ceph.com/en/tentacle/start/hardware-recommendations/), [cephadm](https://docs.ceph.com/en/tentacle/cephadm/install/) | Branch `tentacle` |
| Ceph, open fixes for conditional writes: [ceph/ceph#72109](https://github.com/ceph/ceph/pull/72109), [ceph/ceph#72117](https://github.com/ceph/ceph/pull/72117) | 2026-09-26, 2026-09-27 |
| Rook: [prerequisites](https://rook.io/docs/rook/latest-release/Getting-Started/Prerequisites/prerequisites/), [cluster](https://rook.io/docs/rook/latest-release/CRDs/Cluster/ceph-cluster-crd/), [object storage](https://rook.io/docs/rook/latest-release/Storage-Configuration/Object-Storage-RGW/object-storage/) | v1.21.5 is of 2026-12-18 |
| Hetzner: [overview](https://docs.hetzner.com/storage/object-storage/overview), [supported actions](https://docs.hetzner.com/storage/object-storage/supported-actions), [keys](https://docs.hetzner.com/storage/object-storage/faq/s3-credentials) | 2024-09-23 |
| Hetzner: [object lock](https://docs.hetzner.com/storage/object-storage/howto-protect-objects/protect-object-lock-retention) | 2024-10-18 |

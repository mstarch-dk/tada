---
id: TASK-22
title: 'Object store image: move from pgsty/minio to pgsty/silo'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T09:52:16Z'
updated_date: '2026-12-22T12:37:21Z'
field_updated_at:
  content: '2026-12-22T12:37:21.023Z'
  status: '2026-12-22T12:37:21.023Z'
labels: []
milestone: m-1
dependencies: []
documentation:
  - docs/supply-chain.md
  - docs/runbooks/update-pilot.md
priority: high
type: chore
ordinal: 69000
workflow_history:
  - at: '2026-12-22T09:52:16Z'
    status: In Progress
  - at: '2026-12-22T11:41:12Z'
    checked: {ac: [1, 2, 3, 4, 5, 6, 7, 8]}
  - at: '2026-12-22T12:37:21Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The fork of MinIO that tada uses was renamed from `pgsty/minio` to `pgsty/silo` on 2026-08-06, and the old name has had no release since 2026-08-04. So `make updates` showed no newer version for four months, and `make scan` fails on main because of GHSA-6gx8-r37x-4vw8. The user decided the move on 2026-12-22. Ceph, Hetzner Object Storage, a contract test for S3, configurable bucket names and the unused buckets are not part of it. The live pilot is updated after the merge, with a separate yes of the user.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 No compose file, chart, list, script or test uses pgsty/minio any more, and the new image is pinned as name:tag@sha256:digest with a release at least 7 days old
- [x] #2 make updates sees the releases of pgsty/silo
- [x] #3 make scan passes, without accepted findings for pgsty/minio; a new accepted finding has a checked reason
- [x] #4 An upgrade of a volume filled by the old image keeps buckets, users and object lock, and audit-copier verify passes
- [x] #5 A rollback to the old image with a copy of the volume is tested
- [x] #6 A runbook has the upgrade and the rollback with steps for the pilot, the expected downtime and the backup that comes first
- [x] #7 make check passes, with dev-e2e, the kind suites and pilot-test, and a pull request is open
- [x] #8 The suites audit-test and recorded-data-test pass with the new image
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Release 2026-12-07: older than 7 days, unlike 2026-12-16.
2. Replace the image and the name in the harnesses, remove the accepted findings.
3. Rehearse the upgrade and the way back, and write them in docs/runbooks/update-pilot.md.
4. make check, and a pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22, evidence: make check passed on c8c2ab2 (audit-test, recorded-data-test, dev-e2e, kind-e2e, scan, agentrun-test, gates-test, pilot-test, environment-test), and make kind-deps-check. With 2026-11-12 pinned, make updates proposed 2026-12-07. Upgrade and way back were tried with throwaway volumes, and with the commands of the runbook on the servers of make pilot-test. TestObjectStorageRights failed about once in ten runs with either image, because of the random order of the services in it; fixed, 150 of 150 pass.

Open: the update of the pilot by docs/runbooks/update-pilot.md, after the merge and with the yes of the owner.

2026-12-22, after the merge of https://github.com/mstarch-dk/tada/pull/72 and with the owner's yes: both pilot servers updated from 4575d6a to e8f77a7 by docs/runbooks/update-pilot.md. Fresh backup, volume copied, deploy in 53 s, 4 copied events equal and no delete marker before and after, proof passed (36 checks). Then TestDeleteThroughAnotherBucket was added for SN-2026-020. Open: delete /var/lib/tada/minio-before on the platform server from 2026-12-29.
<!-- SECTION:NOTES:END -->

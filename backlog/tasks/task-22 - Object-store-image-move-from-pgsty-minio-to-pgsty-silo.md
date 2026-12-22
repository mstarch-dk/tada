---
id: TASK-22
title: 'Object store image: move from pgsty/minio to pgsty/silo'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T09:52:16Z'
updated_date: '2026-12-22T10:21:10Z'
field_updated_at:
  content: '2026-12-22T10:21:10.892Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The fork of MinIO that tada uses was renamed from `pgsty/minio` to `pgsty/silo` on 2026-08-06, and the old name has had no release since 2026-08-04. So `make updates` showed no newer version for four months, `make scan` fails on main because of GHSA-6gx8-r37x-4vw8, and the fixes that the fork published since then are missing. The user decided the move on 2026-12-22. Ceph, Hetzner Object Storage, a contract test for S3, configurable bucket names and the unused buckets are not part of it. The live pilot is updated after the merge, with a separate yes of the user.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 No compose file, chart, list, script or test uses pgsty/minio any more, and the new image is pinned as name:tag@sha256:digest with a release at least 7 days old
- [ ] #2 make updates sees the releases of pgsty/silo
- [ ] #3 make scan passes, without accepted findings for pgsty/minio; a new accepted finding has a checked reason
- [ ] #4 An upgrade of a volume filled by the old image keeps buckets, users and object lock, and audit-copier verify passes
- [ ] #5 A rollback to the old image with a copy of the volume is tested
- [ ] #6 A runbook has the upgrade and the rollback with steps for the pilot, the expected downtime and the backup that comes first
- [ ] #7 make check passes, with dev-e2e, the kind suites and pilot-test, and a pull request is open
- [ ] #8 The suites audit-test and recorded-data-test pass with the new image
<!-- AC:END -->

---
id: TASK-63.13
title: 'Pilot: the images of a product''s services reach the sandbox server'
status: To Do
assignee: []
created_date: '2027-01-02T09:29:59Z'
labels:
  - languages
  - pilot
dependencies: []
references:
  - docs/admin/repositories.md
  - deploy/pilot/sandbox/setup.sh
  - definitions/environments/sharpquill.yaml
parent_task_id: TASK-63
priority: medium
type: feature
ordinal: 196000
workflow_history:
  - at: '2027-01-02T09:30:00Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found in 63.9 [Connect sharpquill to the pilot]. An environment can name services that run beside the sandbox, such as Postgres. The sandbox server has no internet, and docker-proxy refuses to fetch an image, so a run on such a product fails when its sandbox is made. market-radar and tada-rehearsal have no services, so nobody met this before sharpquill.

For sharpquill, its one image is fetched by hand while the server is open for an update. That has to be done again for each new product with a service, and for each new version of such an image.

pilot ship brings snapshots, and is probably not enough for these images: tada names a service by the checksum of the registry, and the snapshot of sharpquill had another ID on the server than on the machine that sent it, although its content was the same. This was not tried with an image of a service.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 After the written steps for an update or for a new product, the sandbox server has the image of each service that the environments of the products name, with the checksum from the environment
- [ ] #2 If such an image is missing, tada says so before a run costs anything, and names the image and what to do
- [ ] #3 make pilot-test has a product with a service, and fails when its image is missing on the sandbox server
- [ ] #4 The sandbox server still has no internet outside of an update, and docker-proxy still refuses to fetch images
- [ ] #5 docs/admin/repositories.md describes it in place of the step by hand
<!-- AC:END -->

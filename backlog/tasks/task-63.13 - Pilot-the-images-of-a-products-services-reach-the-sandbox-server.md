---
id: TASK-63.13
title: 'Pilot: the images of a product''s services reach the sandbox server'
status: In Progress
assignee:
  - '@claude'
created_date: '2027-01-02T09:29:59Z'
updated_date: '2027-01-02T09:36:33Z'
field_updated_at:
  status: '2027-01-02T09:33:03.507Z'
  assignee: '2027-01-02T09:33:03.507Z'
  content: '2027-01-02T09:36:33.535Z'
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
  - at: '2027-01-02T09:33:03Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. pilot ship reads the services that a snapshot names, fetches each image by its checksum on the machine of the server administrator, and sends those that are missing first and the snapshot last. It checks at the end that the server finds each one. An image that is named with its checksum can also be sent alone.
2. docker-proxy lets the worker ask whether an image with a checksum is there, and still refuses to fetch one.
3. A run asks at its start, and when it goes on after a wait, whether the images of the services are there. If one is missing it goes to a person, with the image and the command, before an agent or a gate works. failures gives it a class.
4. orchestrator-worker environments lists, for each product, the snapshot and the images that are missing, and fails if there is one. It is a step of the update and of a new product.
5. make pilot-test gets a step: a product with a service, refused while its image is missing, found after pilot ship, and no image can be fetched through docker-proxy.
6. Documentation, diagram, CHANGELOG, make check, draft pull request.

No ADR becomes untrue: ADR-0022 says that the administrator ships images from their own machine and that the worker only reads, and ADR-0005 that the server has no internet.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2027-01-02, trial on a throwaway server with the Docker of the pilot (29.10.1, containerd) and no network:

- docker save and docker load, as pilot ship does it: the image arrives under another checksum (06beb04e instead of 8b91ad9f for postgres:18-alpine), and Docker does not find it by the one that the environment names.
- An archive with the manifests of the registry itself and the layers of linux/amd64: found by the checksum of the environment, and it starts. 118 MB, fetched in 4 s and loaded in 2 s.
- Named by its tag, a second version under the same tag makes the first one impossible to find, which an older snapshot still needs. Named by its checksum, both stay, also after docker image prune.

So an image can be sent without opening the sandbox server. A run reads its services from the snapshot, so the image belongs to the snapshot.
<!-- SECTION:NOTES:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2027-01-02T09:36:23Z by @claude

> How does the image of a service get to the sandbox server? Recommended: pilot ship sends it with the snapshot, from the machine of the server administrator. The server stays closed, and the trial shows that the checksum is kept. The alternative is to fetch it there while the server is open for an update, which opens the server for each new product and each new version of an image.

### Q2

Asked 2027-01-02T09:36:33Z by @claude

> Where does tada tell a person that an image is missing? Recommended: at the start of a run, which then waits for a person and has cost nothing, and in a check that the steps for an update and for a new product contain. No alert by mail: an image disappears only if somebody deletes it.
<!-- SECTION:QUESTIONS:END -->

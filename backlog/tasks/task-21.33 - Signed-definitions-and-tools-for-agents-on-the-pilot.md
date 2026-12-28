---
id: TASK-21.33
title: Signed definitions and tools for agents on the pilot
status: Done
assignee:
  - '@claude'
created_date: '2026-12-26T19:44:39Z'
updated_date: '2026-12-28T16:41:06Z'
field_updated_at:
  status: '2026-12-28T16:41:06.194Z'
  assignee: '2026-12-28T09:17:27.780Z'
  content: '2026-12-28T16:41:06.194Z'
labels:
  - phase-2
  - pilot
milestone: m-2
dependencies:
  - TASK-21.31
references:
  - docs/runbooks
  - docs/threat-model.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
modified_files:
  - cmd/mcp-gateway/main.go
  - cmd/orchestrator-worker/control.go
  - deploy/pilot-images.txt
  - deploy/pilot/README.md
  - deploy/pilot/new-secrets.sh
  - deploy/pilot/pilot
  - deploy/pilot/pilot.env.example
  - deploy/pilot/pilot_test.go
  - deploy/pilot/platform/attention.sh
  - deploy/pilot/platform/compose.yaml
  - deploy/pilot/platform/config/alerts-test.yaml
  - deploy/pilot/platform/config/alerts.yaml
  - deploy/pilot/platform/firewall.nft
  - deploy/pilot/platform/platform-config.sh
  - deploy/pilot/platform/secrets.sh
  - deploy/pilot/platform/start.sh
  - deploy/pilot/proof.sh
  - deploy/pilot/sandbox/compose.yaml
  - deploy/pilot/sandbox/firewall.nft
  - deploy/pilot/test/run.sh
  - dev/affected/rules.go
  - docs/admin/access.md
  - docs/admin/alerts.md
  - docs/admin/security-review.md
  - docs/architecture/deployment.md
  - docs/architecture/platform.svg
  - docs/runbooks/change-pilot-secrets.md
  - docs/runbooks/platform-config.md
  - docs/runbooks/protected-paths.md
  - docs/runbooks/update-pilot.md
  - docs/supply-chain.md
  - docs/threat-model.md
  - internal/mcpgateway/README.md
  - internal/platformconfig/forgejo_test.go
  - internal/platformconfig/metrics.go
parent_task_id: TASK-21
priority: high
type: task
ordinal: 142000
workflow_history:
  - at: '2026-12-26T19:44:40Z'
    status: To Do
  - at: '2026-12-28T09:17:27Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T12:38:20Z'
    checked: {ac: [1]}
  - at: '2026-12-28T12:56:52Z'
    checked: {ac: [4]}
  - at: '2026-12-28T16:17:15Z'
    checked: {ac: [2]}
  - at: '2026-12-28T16:31:35Z'
    checked: {ac: [3]}
  - at: '2026-12-28T16:41:06Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
21.4 [platform-config], 21.17 [MCP gateway] and the backlog tools of 29 [Shared backlog] are built, and the pilot has none of them. The owner decided on 2026-12-26 that the pages go first and alone (21.31 [Pages on the pilot]); this is the second roll-out, with a proof and a yes of its own.

What each part needs is in the notes of its task:
- 21.4: a signing key and a Forgejo account of the owner, the repository platform-config with its protection, the file of signers, signed version 1, an alert for refused versions
- 21.17: agentgateway and mcp-gateway, one more open port for sandboxes, the key between the two, the networks, a new proof
- 29.6 to 29.12: a new signed version of the definitions, and the approval of each backlog tool by an administrator

The yes of the owner to the first real run excludes tools for agents (docs/admin/security-review.md), so controls 1 and 2 need a new look before a real run has them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has said yes to the roll-out, with a list of what it opens, adds and costs
- [x] #2 The signed definitions are synced on the pilot, and an unsigned version is refused there
- [x] #3 A sandbox on the pilot reaches tools only through the gateway, and the backlog tools are approved and answer
- [x] #4 make pilot-test passed before the deployment, and the proof of the pilot covers the new services after it
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Phase 1. Nothing changes on the pilot, GitHub or the pilot's Forgejo.

1. The three services of the tools in deploy/pilot: agentgateway, mcp-gateway and backlog-tools. One published port on the tunnel address for sandboxes, a Docker network for each connection, the keys hook.key and backlog.key, two database roles that exist already, and agentgateway in SANDBOX_SERVICES of both sides.
2. Both firewalls, and proof.sh: agentgateway answers a sandbox, only with a run token; exactly four ports are open after an escape.
3. platform-config: a command pilot platform-config that makes the organisation and the repository on the pilot's Forgejo and protects it, FORGEJO_OWNER for the check of the rules, and the file of signers in the private directory, which reaches only orchestrator-worker.
4. An alert for refused versions, one for a version in Postgres that is not what the owner signed, and one for when nobody looks. A command of orchestrator-worker writes the metrics; the timer tada-attention runs it.
5. The rehearsal gets two steps: tools (a call from the sandbox server without a token, with a token before and after the approval, and after the run has ended; new keys) and definitions (repository, rules, signed version 1, an unsigned tag and one with another key are refused, alert).
6. Runbooks update-pilot, platform-config, change-pilot-secrets and protected-paths, alerts.md, threat model, security review (controls 1 and 2), the diagrams of deployment and services. Small changes, because other sessions work on the same documents.
7. Draft pull request at the first commit, make check once with a full pilot-test.
8. For the owner: what it opens, adds and costs; the steps with check and way back; what only the owner can do; the new look at controls 1 and 2. Then ask for the yes of criterion 1, and stop.

Phase 2, only after that yes: the roll-out by the runbook, with a question before each step that costs money, deletes something or opens access.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
**Phase 1, 2026-12-28. Nothing was changed on the servers, at GitHub or in the pilot's Forgejo.**

- **A mistake in the proof, repaired:** the check of DNS took "there is no such name" for no answer (`pipefail` with a failing `nslookup`). The proofs of 2026-12-26 did not show this one point. The next proof does.
- **The tools reach the bug-fix flow too:** every approved tool that a definition allows is there for its agents. The owner's yes to the first real run excludes tools. So the approval of the tools needs its own yes, or 12.21 [First real bug fix] comes first.
- **The pilot runs `ac65454`.** An update to this branch also brings 42 [Database roles and encryption] and 40 [Messages to a person], with migrations. Recommended: update to `main` before this merge first, with its own proof. Then this roll-out has no migration, and its way back needs no backup.
- **`platform-config` comes after the deployment:** the older check of the rules does not know `FORGEJO_OWNER` and would raise `ProtectionDiffers`.
- **The owner merges alone:** nobody can approve their own pull request in Forgejo, so the owner has the right of an administrator of that repository only, and merges without an approval. The signature is the approval that counts (ADR-0036).
- **Runs still use the definitions in the binary.** The signed versions are only named in the manifest. No task was found that changes this.
- The steps are in `docs/runbooks/update-pilot.md`, "Definitions and tools for the first time".

**Tests, 2026-12-28.** `make pilot-test` in full (171 checks) and `make bugfix-test` passed on `302448a4`; `dev-e2e`, `mcp-test`, `definitions-test` and `scan` on `b1dcb5b7`. Skipped, recommended only: `kind-e2e`, `kill-test`. The rehearsal shows that `backlog-tools` can connect to `mcp-gateway`, because a Docker network has no direction; without `hook.key` it gets no decision there. No criterion is ticked: the roll-out waits for the owner's yes.

**The owner said yes on 2026-12-28** to the roll-out in this order, after the list of what it opens, adds and costs: first an update of the pilot to `main` (`efd6352b`), then the three services, the port and the signed definitions, with the tools approved only for one test run on tada-rehearsal and blocked again afterwards. Each step that opens access, costs money or deletes something is asked for again.

**Changed by the owner on 2026-12-28:** no second full rehearsal; the pilot gets the commit that passed it, `302448a4`. It has `main` up to #195 and this change, so the update and the three services are one deployment. The way back is the backup from before it, because it has migrations 50, 51 and 53 to 55. Order: backup, open the sandbox server, `setup` and `secrets` with `TADA_NO_START=1`, `deploy`, close, `proof`. The secrets are in the encrypted file; nothing is on the servers yet.

**Rolled out on 2026-12-28, first part.** The owner allowed it to go on without them, with the backup, the opening and closing of the sandbox server and the deployment. Both servers went from `ac65454` to `302448a4` (branch of pull request 192, merged as `472fd9f`). Backup 12:41:34 UTC; the internet access of the sandbox server was open from 12:41:59 to 12:43:48; `setup` with `TADA_NO_START=1` 32 s; `secrets` and `deploy` less than 2 minutes; Terraform shows no difference. All services run, 22 audit copies equal those in the database, nobody uses the login `tada_service`, and GitHub answers. **The proof passed at 12:56:25 UTC with 48 checks:** port 8082 of the forwarder asks for the token of a run, four open ports, and nobody answers DNS.

`mcp-gateway` knows the 11 tools of the backlog, and none is approved. **Open, each with the owner:** the signing key and the user in Forgejo, `platform-config` with version 1, an unsigned version that is refused, and the approval of the tools for one test run. `DefinitionsUnknown` fires until version 1 is signed. Then the documents that say "not on the servers yet" have to change, also for 42 [Database roles and encryption].

**Signed definitions on the pilot, 2026-12-28, with the owner.** The owner made the key and the user in Forgejo; `platform-config` was made at 16:08 UTC and the check of the rules ran without an error. The owner signed version 1, which was stored at 16:12:23 UTC; its five folders equal those of `302448a4`, and `DefinitionsUnknown` ended. The owner then pushed a tag `v2` without a signature: `definitions: refused v2: it has no signature` at 16:15:23 UTC, only version 1 stayed in Postgres, `DefinitionsRefused` fired, and the owner got its mail. The tag is deleted, and the server counts no refused version any more. Open: the test run with the tools.

**The test run with the tools, 2026-12-28, with the owner's yes.** The owner read and approved five tools: `search`, `read`, `ask`, `note` and `propose`, which are those of the agent for bug fixes. The other six are for plans and stayed hidden, so they are not tried on the pilot. Run `01a2bd78-7e15-7988-8d73-503d6c359ac2` on tada-rehearsal with `mistral-5-flash` cost EUR 0.0309, and the owner said yes to its plan. In `tool_calls`, eight calls, all succeeded: `search` 2, `read` 2, `note` 3, `propose` 1, which made the draft TR-4. `ask` was not called, because it ends the work of the agent. The log of agentgateway shows the calls from the sandbox server with the id of the run; that nothing else is open to a sandbox was shown by the proof of 12:56:25 UTC. At 16:30:53 UTC the five tools were blocked again and the data level went from `eu` back to `none`. The change passed its gates and waits in staging; nobody has to approve it. Left to do: the documents that say "not on the pilot yet".

**Done, 2026-12-28.** The documents and two ADR lines say what runs on the pilot now (pull request 200). Before 12.21 [First real bug fix], the controls 3 to 11 of the security review have to be compared with `302448a4`; only 1 and 2 were. Runs still take their definitions from the binary, and no task changes that.
<!-- SECTION:NOTES:END -->

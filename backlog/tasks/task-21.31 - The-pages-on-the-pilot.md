---
id: TASK-21.31
title: The pages on the pilot
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T20:38:47Z'
updated_date: '2026-12-26T22:05:14Z'
field_updated_at:
  status: '2026-12-26T22:05:14.300Z'
  assignee: '2026-12-26T19:44:41.199Z'
  content: '2026-12-26T22:05:14.300Z'
labels:
  - phase-2
  - pilot
milestone: m-2
dependencies:
  - TASK-12.17
references:
  - docs/runbooks
  - docs/threat-model.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/adr/0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md
parent_task_id: TASK-21
priority: high
type: task
ordinal: 111000
workflow_history:
  - at: '2026-12-23T20:38:48Z'
    status: To Do
  - at: '2026-12-26T19:44:41Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T22:02:08Z'
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-26T22:05:14Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
21.20 [UI v1] is built, and the pilot does not have its pages. There, releasing items, answering requests and approving plans are possible only on them. api first needs an address of its own, because cookies ignore ports (ADR-0035).

On 2026-12-23 the owner had decided on one roll-out for all of phase 2. On 2026-12-26 they changed that: the pages go first, and signed definitions and tools for agents follow in a task of their own, 21.33 [Definitions and tools on the pilot].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner has said yes to the roll-out, with a list of what it opens, adds and costs
- [x] #2 The pages run on the platform server behind the login
- [x] #3 make pilot-test passed before the deployment, and the proof of the pilot covers all new services after it
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Proposed on 2026-12-26 on 2dfb3d7. Nothing is built or changed on a server. It waits for the answers to the questions below.

**In short:** the platform server gets a second address in the VPN, 10.78.0.254, where only `api` answers with the pages. Everything else stays at 10.78.0.1. The pages go first and alone; signed definitions and tools for agents follow in a second roll-out.

### 1. How the browser reaches api

What the login needs (read in internal/auth, internal/webui, cmd/api and deploy/pilot):

- `WEB_URL` alone decides the cookie. With http it is `tada_session`, `HttpOnly` and `SameSite=Strict`. With https it is also `Secure` and `__Host-`. `api` speaks no TLS itself, so https needs a proxy in front.
- Dex needs one more line: `<WEB_URL>/auth/callback` in `redirectURIs`. The image of tada has the pages already.
- **The issuer of Dex must stay `http://10.78.0.1:5556/dex`.** tada knows people by issuer and subject, so with another issuer everybody is a new person, and roles other than that of the first administrator are gone.
- The callback of the GitHub OAuth app leads to Dex and not to `api`, so it stays as it is in every way below.

Tried on 2026-12-26 with headless Chromium and small stand-ins for `api` and Forgejo, on this machine:

| Address of api | Does a page on another port get the cookie? |
| --- | --- |
| Same address, http (what is refused today) | **Yes** |
| A name of its own over http, on the same address | **Yes.** Forgejo also answers under that name, and a hostile page can send the browser there |
| A name of its own over https, on the same address | No, over http. A hostile service with TLS would need a certificate for the name |
| An address of its own, http | No, and a request from there arrives without the cookie |

So ADR-0035 is not exact: "a host name of its own" is not enough without https or an address of its own. Step 1 corrects it.

| Way | On computer and phone | Costs | Becomes public | What can go wrong |
| --- | --- | --- | --- | --- |
| **A. An own VPN address for api, http (recommended)** | Nothing, if `AllowedIPs` is `10.78.0.0/24` as in the runbook. Open `http://10.78.0.254` | €0 | Nothing | See "What stays open". The browser says "not secure" |
| B. A name and https with a certificate of Let's Encrypt | Nothing, but some home routers refuse a public name that leads to a private address | €0 with a domain of your own, otherwise about €10 to 15 a year (estimate) | The name, for ever, in the public lists of certificates, and its private address in DNS | A proxy more. The server holds a key that can change DNS. If renewal fails, the pages are closed: certificates last 64 days from 2027-02-10 and 45 days from 2028-02-16 (letsencrypt.org) |
| C. https with a certificate authority of our own | Install and trust it on each device and browser; the name needs DNS in the VPN | €0 | Nothing | Whoever steals its key can imitate other sites to these devices, unless it is limited to one name. Renewal by hand |
| D. An SSH tunnel to `localhost` | A command each time; hardly possible on a phone | €0 | Nothing | `localhost` has the same problem with ports, among others with the local stack |
| E. A tunnel or VPN of a provider | Another app or account | Free or paid | An outside service is part of the way in | Against "only over our VPN" |

**Why A:** it closes exactly the hole for which the pages wait. It needs no name, no certificate, no new service, image or secret, and is the same in every installation. WireGuard encrypts up to the server, and behind it only `api` is in that network.

**What stays open with A:** when the VPN is off, a hostile network, such as a Wi-Fi, can answer at this private address. It could take the cookie, which is of no use without the VPN, or put a false page into the browser that acts later when the VPN is on. https would stop that. Forgejo, Grafana, Dex and the command line have the same gap today. Until then: open tada only while the VPN is on, and leave it on in foreign networks. **Go over to B** when a second person approves, or when tada is used often in foreign networks. The code is ready for that: `WEB_URL` with https is enough for the cookie. Another installation with a domain can do so from the start; the proxy is not part of this plan.

### 2. Pages first

**They can go alone.** Neither `api` nor the pages need `platform-config`, `agentgateway`, `mcp-gateway` or `backlog-tools`.

| Works then | Does not work until the second roll-out or later |
| --- | --- |
| Runs, evidence, difference; approve and reject | Agents have no tools: they cannot ask, note, propose, or read other items during a run |
| Write, order and release items; answer requests that people raise | The agent that plans: it needs the tools, so there are no plans to approve except imported or hand-made ones |
| Models, scoreboard, tokens for assistants, links from an assistant to a page | Signed definitions. Runs use those in the program anyway, as now |
| Released items begin by themselves only where an administrator switches it on, as now | The pipeline `work` with a real model: 21.24 [Review of the general pipeline]. Answering a run: the command line |

- **For it:** the pages are what the owner misses, and are small. The yes of 2026-12-26 to the first real run excludes tools for agents, so everything together would mix a small change with one that needs a new look at security. 12.21 [First real bug fix] could use the pages.
- **What the second roll-out costs:** no money. Once more `make pilot-test` (20 to 30 minutes), a deployment with proof (about 10 to 15 minutes without runs, the sandbox server open to the internet for about 4 of them), and one more yes.
- **Recommendation:** pages first. After a yes, a new task gets criteria 2 and 3 and their part of 5, and 21.24 waits for that one too.

### 3. Steps

**Step 1. Pull request: the address and the pages.**

- `common/addresses.env`: `PAGES_IP=10.78.0.254`. `platform/setup.sh`: a second address on `wg0`, also set at once, because `wg syncconf` does not change addresses; stop if a device in `vpn-peers.conf` has it.
- `platform/firewall.nft`: the VPN also reaches ports published there.
- `platform/compose.yaml`: `api` is published on `10.78.0.254:80` **instead of** `10.78.0.1:8080`, with `WEB_DIR` and `WEB_URL`. `config/dex.yaml`: the callback of the pages.
- `platform/start.sh`: restart Dex when its file changed. It reads the file only when it starts, and Compose does not notice; without this the login fails.
- `proof.sh`: the new address is closed for sandboxes. `pilot_test.go`: only `api` may use this address, and nobody else may.
- Documents: ADR-0035 with the correction, the threat model (T12, T26), the look at control 9 in `security-review.md`, set-up and update runbooks (with the way back), `getting-started.md`, `guide/README.md`, `assistants.md`, `access.md`, the README of the pilot, the diagrams `deployment.md` and `services.md`.

**Its test:** `make check`, with `make pilot-test`, which must show:

1. Over the VPN, the page and its script load at the new address. Of all services only `api` answers there (SSH too, as on every address of the server). `api` does not answer at `10.78.0.1` any more, and nothing new answers from the internet or from a sandbox.
2. **A page on another port cannot use the session:** with a session written into the test database, the cookie works at the new address. A client that keeps cookies as a browser does sends none to Forgejo, Grafana, Temporal or Dex. `api` refuses a request with the cookie and the origin `http://10.78.0.1:3000`. The same client **does** send it when the address is shared, so the test can fail.
3. The login leads through Dex to GitHub with the new callback, and Dex refuses another callback.
4. All of it also after a restart, after a second `setup`, and after a restore.

The login with the real GitHub cannot be rehearsed. Step 3 shows it.

**Step 2. The owner merges, and says yes to the roll-out** with the list in part 4.

**Step 3. Roll-out,** about 15 minutes, with no run active:

1. Look at the active runs, and make a backup.
2. Open the sandbox server to the internet (`sandbox_maintenance`), because `setup` needs it on both servers.
3. `pilot setup` **before** `pilot deploy`: Docker cannot use an address that does not exist yet. `setup` starts the new settings with the images that run now, which have the pages.
4. `pilot deploy`, close the sandbox server, `pilot proof`.
5. The owner logs in, and opens the backlog and a run. In the same browser, Forgejo gets no cookie of tada.
6. Write down the result here, and tick criterion 4.

**The way back:** check out the commit from before, `pilot deploy`, `pilot proof`, about 7 minutes. This plan brings no migration; look at the time whether something else on `main` does, because then the way back is the backup. The second address may stay, because nothing listens on it. To close only the pages at once: `docker stop tada-api-1` on the platform server, which also stops the command line, while runs go on.

**Step 4. Second roll-out, a task of its own:** 21.4 [platform-config], 21.17 [MCP gateway] and the backlog tools. Its plan comes then.

**Only the owner can:** answer the questions, merge, say yes to the roll-out, open and close the sandbox server (it needs the token of Hetzner), log in at GitHub, and make the key of the phone.

**On the devices of the owner:** set `TADA_API=http://10.78.0.254`, run `tada login` again, and make the token of an assistant for the pilot again, because the command line keeps them for each address. A phone needs the WireGuard app and a block of its own in `vpn-peers.conf`.

### 4. What it opens, adds and costs

| | |
| --- | --- |
| **Opens** | One address inside the VPN, with one port. Nothing towards the internet or the sandboxes. Port 8080 at the old address closes. During the roll-out, the sandbox server has internet for about 4 minutes. With a phone: one more device that reaches everything in the VPN |
| **Makes possible** | Releasing items, answering requests and approving plans in a browser, for whoever has the role. An approval still needs a login of the last hour |
| **Adds** | No service, image, secret, database change or account. One address, one rule, one line for Dex |
| **Costs** | €0 for servers and services, and no model. A pilot without runs for about 15 minutes |
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 12.18 [Pilot: ten tasks] is cancelled by the owner. The security review stays the condition.

2026-12-26, step 1 is built: https://github.com/mstarch-dk/tada/pull/170. make check with the full make pilot-test passed on 3430bd3, with the new step pages. Two mistakes in the new test itself were repaired first: it could take a service that does not answer for one that gets no cookie. Not shown: the login with the real GitHub, and a real browser on the pilot. Next: the merge and the yes of the owner to the roll-out; the key of the phone. After the roll-out: the documents that say that the pilot has no pages (guide/README, getting-started, introduction, assistants, services.md, flow.svg, capabilities).

2026-12-26, on the pilot: ac65454, and an iPhone in the VPN.
- 1: the owner got the list of what it opens, adds and costs, said yes to it, and again before the set-up.
- 2: http://10.78.0.254 answers, and the owner logged in with the real GitHub on a computer and a phone, and opened a run and the backlog. Nothing else answers at that address but SSH, and api no longer at 10.78.0.1.
- 3: make pilot-test passed on 3430bd3 before it. The proof passed at 22:00:48Z with 38 checks, among them the new address.
- Not looked at: the cookies in the browser's developer tools at Forgejo. The rehearsal shows with curl that no other service gets the session.
- Found and repaired: api could not read the reports of gates, because the object storage sets rights only when it starts. Set by hand on the pilot with a yes of the owner; https://github.com/mstarch-dk/tada/pull/174 makes it permanent. Its new check in the rehearsal has not run: the owner decided on no tests for this fix.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The pages of tada run on the pilot since 2026-12-26, at http://10.78.0.254 inside the VPN, for a computer and a phone. api has this address alone, because cookies ignore ports (ADR-0035). PRs 170 and 174. The rehearsal check for the rights in object storage, from PR 174, has not run yet, by decision of the owner; the next make pilot-test runs it. PR 174 itself reaches the pilot with the next update; the right is set there already. The rest of phase 2 on the pilot is 21.33 [Definitions and tools on the pilot].
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-26T19:10:41Z by @claude

> **How should your browser reach tada on the pilot?** Recommendation: way A, an address of its own in the VPN, `http://10.78.0.254`. It costs nothing, needs no certificate and makes nothing public. The browser says "not secure", although the VPN encrypts; open tada only while the VPN is on. The alternative is way B, https with a name in a domain of yours: safer in foreign networks, but the name becomes public, and the server gets a key that can change your DNS.

Answered 2026-12-26T19:44:37Z by @mstarch

> Way A, the own address in the VPN. Yes, as recommended (owner, 2026-12-26).

### Q2

Asked 2026-12-26T19:10:42Z by @claude

> **May the pages go first, alone?** This would change your decision of 2026-12-23 for one roll-out. Recommendation: yes. Signed definitions and tools for agents follow in a task of their own, with a second proof and a second yes. That costs no money, about 15 more minutes without runs, and one more rehearsal. Together, the pages would wait for the larger part.

Answered 2026-12-26T19:44:37Z by @mstarch

> The pages go first, alone. This replaces the decision of 2026-12-23. Yes, as recommended (owner, 2026-12-26).

### Q3

Asked 2026-12-26T19:10:43Z by @claude

> **Should your phone get into the VPN in the same roll-out?** Recommendation: yes, if you want to decide there. You need the WireGuard app and make a key on the phone. It then reaches everything in the VPN, as your computer does; Forgejo, Grafana and SSH still ask for their own login. Later is possible too, but needs another set-up and proof. If you lose the phone, its access is removed with one command.

Answered 2026-12-26T19:44:39Z by @mstarch

> The phone gets into the VPN in the same roll-out. Yes, as recommended (owner, 2026-12-26).
<!-- SECTION:QUESTIONS:END -->

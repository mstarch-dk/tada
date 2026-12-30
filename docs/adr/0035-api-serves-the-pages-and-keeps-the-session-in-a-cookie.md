# ADR-0035: `api` serves the pages and keeps the session in a cookie

- **Status:** Accepted
- **Date:** 2026-12-22
- **Changed:** 2026-12-30, TASK-60
- **Deciders:** Martin Starch

## Context

People see runs and evidence on pages, and decide there. [ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md) says that the browser gets a session cookie and not a token, and [ADR-0007](0007-go-control-plane-with-a-react-and-typescript-ui.md) chose React and TypeScript. This record says who serves the pages, how the login of a browser works in detail, and what a page may read.

- The pages show text of agents, which can attack the reader (threat T12), to a person who can approve (threat T26).
- The pilot is reached without TLS, inside a VPN. Forgejo, Grafana and the Temporal UI are on the same host, at other ports.

## Decision

**`api` serves the built pages from its own address, and only where the deployment sets that address. A browser has its session in a cookie that no script can read.**

1. **One address for pages and API.** The image of tada has the pages. `api` serves them if `WEB_DIR` and `WEB_URL` are set, in the chart with `web.url`. Without them it is only the API, and accepts no cookies.
2. **The login** uses the authorization code flow with PKCE, state and nonce. These wait for at most 10 minutes in a cookie of their own. `api` exchanges the code, so the browser never has a token of Dex. A new login ends the old session.
3. **The session cookie** is `HttpOnly` and `SameSite=Strict`. With https it is also `Secure` and has the prefix `__Host-`. The limits of ADR-0019 stay: 30 days, or 7 days without use.
4. **`api` refuses requests from pages of other addresses,** by `Sec-Fetch-Site` and `Origin`. That includes other ports of the same host.
5. **Nothing from outside runs.** The content security policy allows only files and requests of `api` itself, and Trusted Types forbid making HTML from text. Text of an agent is shown in two ways, each in one place of the code: as it is, or as Markdown that a parser splits into parts and the page builds as elements. HTML in it stays text, images do not load, and links are not clickable. A test finds other ways.
6. **An approval names the tree that the page shows,** through the same RPC as `tada approve`. The page of a run that goes on and the page *Waiting for me* look for news by themselves while their tab is visible. They never exchange what a person decides about or writes: the page says that there is something new, and the person loads it. After the end of a run, its page changes only when a person asks. A request that a page sends by itself does not count as use of the session, so an open page does not keep an unused session alive.
7. **A `viewer` may read the reports of gates.** `api` may therefore read `artifacts/<run>/gates/` in object storage, and still no patches or baselines. The pages show whatever fields a report has, so a new gate needs no change in them.

## Consequences

- No new service, port, image or credential.
- The pages and the API always have the same version.
- **Cookies ignore ports.** A browser also sends the cookie to Forgejo, Grafana and the Temporal UI when they share the host name with `api`. Whoever controls one of them could take a session. So **`api` needs an address of its own, where nothing else answers a browser.** The pilot has one in the VPN. A host name of its own is not enough: every service on the same address answers under that name too, and a hostile page can send the browser there. Tried with Chromium:

  | `api` has | Does another port get the cookie? |
  | --- | --- |
  | The address of the others, over http | Yes |
  | A name of its own on that address, over http | Yes |
  | A name of its own on that address, over https | No, over http. A hostile service with TLS needs a certificate for the name |
  | An address of its own, over http | No |

  An address needs no certificate, makes no name public, and is the same in every installation. **Left over without https:** while the VPN is off, a hostile network can answer at this address. It could take the cookie, which is of no use without the VPN, or put a false page into the browser that acts when the VPN is on again. An installation with a domain can put a proxy with https in front; `WEB_URL` then makes the cookie stricter by itself, and Dex needs the new callback. **The issuer of Dex must not change,** because tada knows people by it.
- Without https, somebody inside the VPN who can read the traffic can take a session. The same holds for the command line today.
- Dex must know `<address>/auth/callback` in every environment with pages.

## Alternatives considered

- **A web server of its own for the pages.** One more image and one more allowed connection, and requests from one address to another, which need rules (CORS) and a weaker cookie.
- **The pages inside the binary of `api`.** Every `go build` and `go test` would need Node first, or files that are generated and committed.
- **A token in the storage of the browser.** Any script in the page could read it.
- **The state of a login in the database.** It needs a migration and a clean-up, for something that one browser has for 10 minutes.
- **A library that makes HTML from Markdown.** Its HTML would need a sanitiser that must never have a bug, and an exception from Trusted Types.

## Revisit trigger

A second person approves changes, somebody often uses the pages in foreign networks (then https), the pages get a public address, or a page must show images or downloads.

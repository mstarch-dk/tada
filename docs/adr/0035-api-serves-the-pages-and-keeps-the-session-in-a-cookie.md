# ADR-0035: `api` serves the pages and keeps the session in a cookie

- **Status:** Proposed
- **Date:** 2026-12-22
- **Deciders:** Martin Starch

## Context

TASK-21.20 [UI v1] gives people pages with runs, evidence and approval. [ADR-0019](0019-dex-for-people-and-own-credentials-for-each-run.md) says that the browser gets a session cookie and not a token, and [ADR-0007](0007-go-control-plane-with-a-react-and-typescript-ui.md) chose React and TypeScript. Open were who serves the pages, how the login of a browser works in detail, and what a page may read.

- The pages show text of agents, which can attack the reader (threat T12), to a person who can approve (threat T26).
- The pilot is reached at an address without TLS, inside a VPN. Forgejo, Grafana and the Temporal UI are on the same host, at other ports.

## Decision

**`api` serves the built pages from its own address, and only where the deployment sets that address. A browser has its session in a cookie that no script can read.**

1. **One address for pages and API.** The image of tada has the pages. `api` serves them if `WEB_DIR` and `WEB_URL` are set, in the chart with `web.url`. Without them it is the API of before, and accepts no cookies.

   *Note 2026-12-25, TASK-37.2 [Prepare a decision]: `GetCaller` says this address, or that there is none, so that `tada mcp` gives a person links that work. `TADA_API` can be another address, and the pilot has no pages.*
2. **The login** uses the authorization code flow with PKCE, state and nonce. These wait for at most 10 minutes in a cookie of their own. `api` exchanges the code, so the browser never has a token of Dex. A new login ends the old session.
3. **The session cookie** is `HttpOnly` and `SameSite=Strict`. With https it is also `Secure` and has the prefix `__Host-`. The limits of ADR-0019 stay: 12 hours, 1 hour without use, and a login of the last hour for an approval.
4. **`api` refuses requests from pages of other addresses,** by `Sec-Fetch-Site` and `Origin`. That includes other ports of the same host.
5. **Nothing from outside runs.** The content security policy allows only files and requests of `api` itself, and Trusted Types forbid making HTML from text. The code has one place that shows text of an agent, and a test finds others.
6. **An approval names the tree that the page shows,** through the same RPC as `tada approve`. The page does not refresh by itself: the tree could change under the eyes of the person, and an open page would keep an unused session alive.
7. **A `viewer` may read the reports of gates.** `api` may therefore read `artifacts/<run>/gates/` in object storage, and still no patches or baselines. The pages show whatever fields a report has, so a new gate needs no change in them.

## Consequences

- No new service, port, image or credential.
- The pages and the API always have the same version.
- **Cookies ignore ports.** A browser also sends the cookie to Forgejo, Grafana and the Temporal UI when they share the host name with `api`. Whoever controls one of them could take a session. So the pages go nowhere where they share an address, before that is solved.

  *Decided 2026-12-26 by the owner, TASK-21.31 [Pages on the pilot]:* **on the pilot, `api` has an address of its own in the VPN, `http://10.78.0.254`, and nothing else answers there for a browser.** This text said before that a host name of its own is enough. It is not: every service on the same address answers under that name too, and a hostile page can send the browser there. Tried with Chromium:

  | `api` has | Does another port get the cookie? |
  | --- | --- |
  | The address of the others, over http | Yes |
  | A name of its own on that address, over http | Yes |
  | A name of its own on that address, over https | No, over http. A hostile service with TLS needs a certificate for the name |
  | An address of its own, over http | No |

  An address needs no certificate, makes no name public, and is the same in every installation. **Left over without https:** while the VPN is off, a hostile network can answer at this address. It could take the cookie, which is of no use without the VPN, or put a false page into the browser that acts when the VPN is on again. An installation with a domain can put a proxy with https in front; `WEB_URL` then makes the cookie stricter by itself, and Dex needs the new callback. **The issuer of Dex must not change,** because tada knows people by it.
- Without https, somebody inside the VPN who can read the traffic can take a session. The same holds for the command line today.
- Dex must know `<address>/auth/callback` in every environment with pages.
- The diagrams in [services.md](../architecture/services.md), `platform.svg` and `package.svg` show `web` as built.

## Alternatives considered

- **A web server of its own for the pages.** One more image and one more allowed connection, and requests from one address to another, which need rules (CORS) and a weaker cookie.
- **The pages inside the binary of `api`.** Every `go build` and `go test` would need Node first, or files that are generated and committed.
- **A token in the storage of the browser.** Any script in the page could read it.
- **The state of a login in the database.** It needs a migration and a clean-up, for something that one browser has for 10 minutes.
- **Sanitised Markdown for text of agents,** which the threat model allows. It needs a library that must never have a bug. Plain text is enough for reviews now.

## Revisit trigger

A second person approves changes, somebody often uses the pages in foreign networks (then https), the pages get a public address, or a page must show Markdown, images or downloads.

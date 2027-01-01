# ADR-0050: A person talks to tada through their own assistant

- **Status:** Accepted
- **Date:** 2026-12-22
- **Changed:** 2027-01-01, TASK-21.37: handing in a review
- **Deciders:** Martin Starch

## Context

People who develop software mostly work with an assistant already, such as Claude Code. It reads and writes the backlog all the time, and could show what waits in tada. But it also reads the web, code and texts of strangers, and one of them can mislead it ([T32](../threat-model.md#t32-misled-assistant-of-a-person)). tada sees only what the model sends, and not what the person said.

## Decision

**The conversation with tada is the one with the person's own assistant, through `tada mcp` or the command line. The assistant has a token of its own. With it, it may read, write the backlog and prepare a decision, and never makes one.**

1. **No more rights than the person, and fewer.** What an assistant may do is a list, and everything else is refused. So a new action is closed to it at first.

   | An assistant may, as far as the role of its person goes | It may not |
   | --- | --- |
   | Read items, requests, plans, runs, changes and the status | Read transcripts |
   | Create, edit, link, take and decline items, and raise requests | Release an item, or answer a request |
   | Pass on the answer of its person to a question of a run | Say yes to the plan of a run |
   | Change a mode towards more stops ([ADR-0040](0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md)) | Change it towards fewer |
   | Ask for a review, where the setting of [ADR-0039](0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md#when-a-reviewer-looks) allows it | Change that setting |
   | Hand in its review of a change that waits, as advice | Make it count as a review, or send it to an agent |
   | Prepare a decision, and hand over the address of the page | Start a run other than a review round, steer, pause, take over or stop a run, approve or reject a change or a plan, change settings |

2. **A "yes" in the conversation decides nothing.** The person decides on the page or with their own command line.
3. **The answer to a question is the one exception,** decided by the owner on 2026-12-26: a run goes on without a click. A misled assistant can steer a run this way, and the gates, the reviewer and the merge still come after it.
4. **The token ends after 30 days,** after 7 days without use, or when its person ends it. It lives longer than a session because a person renews it by hand. A logout does not end it. The roles of the person count at each request.
5. **The person's own session stays out of its reach.** The command line keeps the session in a file that an assistant on the same account can read. So people decide on the pages, or on another account, and keep only the token of the assistant where it works.
6. **The history names both:** "by the assistant of".
7. **tada has no chat of its own,** and does not become an editor. The gateway for tools ([ADR-0015](0015-use-agentgateway-with-a-tada-policy-service-for-mcp-tools.md)) stays for runs only.

[Work with an assistant](../assistants.md) says how to set it up and use it.

## Consequences

- A stolen token works for up to 30 days if it is used at least every 7 days, with the rights of an assistant only.
- The limit holds only if point 5 does. tada cannot check that.
- What an assistant can do with the person's own login at GitHub is outside tada.
- The MCP server is a command on the person's machine and not an address of `api`. It reads the token for each call, and finds the repository from the checkout.

## Alternatives considered

- **A chat on the pages of tada.** It needs a way from `api` to a model, a budget outside runs, a place for the conversations and an entry in the threat model. Somebody with an assistant would gain little.
- **The session of the person for the assistant.** Nothing to build. But then every text that misleads the assistant can release and approve.
- **Assistants through the gateway for tools.** One entrance for all. But its calls belong to a run, with its token, tools and budget, and a conversation has none of these.
- **MCP as the only way in.** People and scripts need a command line anyway.
- **A token that ends with the session.** Safer, but the person would paste a new one every day.

## Revisit trigger

- Somebody who should use tada has no assistant. Then a chat on the pages is worth a decision, with the rights of an assistant and not those of the person.
- An assistant answered a run in a way that its person did not want.

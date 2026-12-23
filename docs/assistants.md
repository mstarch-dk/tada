# Work with an assistant

How an assistant such as Claude Code uses the backlog of tada (Think, Architect, Develop, Assure) for you, and how your own session stays out of its reach. Decided in [ADR-0038](adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md#who-may-do-what).

**An assistant reads the web, code and texts of strangers, and one of them can mislead it. So it gets a token of its own, and never your session.**

| With the token of an assistant | |
| --- | --- |
| Read items, runs and changes | As far as your role allows |
| Create, edit, link, take and decline items, add notes, raise requests | As far as your role allows |
| Release an item to tada, start, steer or stop a run, approve or reject a change, answer a request | **Refused** |
| Read transcripts; change people, tools or settings; delete items; export or import the whole backlog; make tokens | **Refused** |

Whatever is added to tada later is refused too, until somebody allows it for assistants. The history names both: "claude-laptop, the assistant of mona".

## Set it up

1. **Make a token** on the page Assistants of tada, and give the assistant a name. You see the token once.
2. **Store it where the assistant works.** This asks for the token:

   ```bash
   tada login --assistant
   ```

3. **Give the assistant the tools,** once for each checkout. For Claude Code:

   ```bash
   claude mcp add tada -- tada mcp
   ```

   Other clients start the command `tada mcp` as an MCP server over standard input and output. The repository comes from the remote `origin` of the checkout, from `TADA_REPOSITORY`, or from `tada mcp --repo <owner/name>`. `TADA_API` is the address of the server.

The assistant can also use the [commands](guide/commands.md#items), and `tada agent-instructions` tells it how to work. Both ways have the same rights.

**The token ends** 30 days after you made it, after 7 days without use, or when you end it on the page. The page shows the dates, and so does `tada assistant list`. Your own session is shorter, and its end or a logout does not end the token. When you lose your last role, it can do nothing any more.

**To renew it,** repeat steps 1 and 2. The assistant says so when its token has ended. A new one counts at once, without a restart of the assistant. If the old one has not ended yet, end it first, or choose another name.

**End the token when you stop using the assistant.** Whoever has it can read and change the backlog for you until it ends.

Without the pages, `tada assistant token <name>`, `tada assistant list` and `tada assistant end <name>` do the same. They need your session, so run them on another account or machine than the assistant.

## Keep your session away from it

**tada cannot tell you and an assistant apart if it uses your session.** The token helps only if your session is not where the assistant can take it.

1. **Do not log in with the command line where the assistant works.** The session would be in `~/.config/tada/sessions.json`, which every program of your account can read. `tada login` refuses while the token of an assistant is stored there, `tada login --assistant` refuses while your session is, and `tada mcp` never uses a session. If you logged in there before, end that session with `tada logout`.
2. **Release, approve and answer on the pages,** in your browser. When an assistant changes the title, text or criteria of a released item, or the text of its epic, the release ends and you release it again.
3. **Do not let the assistant use that browser.** An assistant that controls a browser in which you are logged in acts as you. Give it another browser profile, and log out of tada when you have finished.
4. **Better: give the assistant an account of its own,** a container or a virtual machine. Programs of one account can read each other's files, also those in which a browser keeps its cookies. Only a separate account closes this.
5. **Never confirm a login that you did not start.** `tada login` shows an address and a code. If an assistant sends you one, whoever started it gets your session.
6. **Your login at GitHub counts too.** With it, an assistant can merge a pull request there, which tada neither sees nor stops. Give it a token for GitHub that may not merge into `main`, or review what it merges.

Check what the assistant has, on its account:

```bash
tada whoami
```

It must say "the assistant of" and your name.

On a development stack none of this protects anything: its login needs no password.

## If something looks wrong

End the token on the page. It is refused from the next request on. Then look at the [history](guide/commands.md#items) of the items that it changed, with `tada item history <number>`. The audit log has `assistant.token_created` and `assistant.token_ended`. What remains possible is in the threat model, under [T32](threat-model.md#t32-misled-assistant-of-a-person).

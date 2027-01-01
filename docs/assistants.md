# Work with an assistant

How an assistant such as Claude Code uses the backlog of tada (Think, Architect, Develop, Assure) for you, reads runs, plans and changes, and how your own session stays out of its reach. Decided in [ADR-0038](adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md#who-may-do-what).

**An assistant reads the web, code and texts of strangers, and one of them can mislead it. So it gets a token of its own, and never your session.**

| With the token of an assistant | |
| --- | --- |
| Read items, requests, plans, runs, the results of gates, changes and the status, and prepare a release | As far as your role allows |
| Create, edit, link, take and decline items, add notes, raise requests | As far as your role allows |
| Pass on your answer to a question of a run, which then goes on; let tada stop for you more often | If your role is `operator` or higher |
| Let tada's reviewer look at a change more often, or at one that waits for your decision | If your role is `operator` or higher, and [an assistant may ask](guide/runs.md#choose-who-may-ask-for-a-review). At first, none may |
| Hand in what it found in a change that waits for a decision, as [advice](guide/decide.md#advice-from-an-assistant) for whoever decides | If your role is `operator` or higher |
| Confirm that a text with [a secret in it](guide/backlog.md#if-tada-finds-a-secret-in-your-text) is stored. The assistant takes it out, or you write the text yourself | **Refused** |
| Release an item to tada, say yes to the plan of a run, let tada stop for you less often, let its reviewer look less often, say who may ask for a review, start, steer, pause, take over or stop a run, approve or reject a change, approve a plan, answer a request | **Refused** |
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

**The token ends** 30 days after you made it, after 7 days without use, or when you end it on the page. The page shows the dates, and so does `tada assistant list`. Your own session has the same limits, and its end or a logout does not end the token. When you lose your last role, it can do nothing any more.

**To renew it,** repeat steps 1 and 2. The assistant says so when its token has ended. A new one counts at once, without a restart of the assistant. If the old one has not ended yet, end it first, or choose another name.

**End the token when you stop using the assistant.** Whoever has it can read and change the backlog for you until it ends.

Without the pages, `tada assistant token <name>`, `tada assistant list` and `tada assistant end <name>` do the same. They need your session, so run them on another account or machine than the assistant.

## Begin a usual conversation

`tada mcp` offers four conversations by name, as prompts of MCP. In Claude Code, type `/` and choose one from the menu, or type its name:

| Command in Claude Code | What you get |
| --- | --- |
| `/mcp__tada__what_waits` | What needs you now, why, the most urgent first, and where you decide |
| `/mcp__tada__write_item "The export is slow"` | An item that somebody else can do and check. The assistant looks for a similar one, asks what is missing, and creates it when you agree with the text |
| `/mcp__tada__prepare_release MR-12,MR-14` | What tada can do tonight, what is missing, and the page with these items chosen. Also with an epic |
| `/mcp__tada__go_through_change MR-12` | What the change does, which criterion is shown by what, what was not checked, and what speaks against it. Also with the id of a run |

- **Put a text with spaces in quotation marks,** and write numbers with commas and without spaces. Claude Code passes on only the first word otherwise, and says nothing. The assistant begins with what arrived, so that you notice.
- **Without the part after the name,** the assistant asks, or proposes something.
- `tada` in the command is the name that you gave the server in the [set-up](#set-it-up).
- A prompt has only words of tada and what you typed, and no text of the backlog. It decides nothing.

Other clients show prompts in their own way, or not at all. Then ask in your own words: the assistant has the same ways of working in its instructions.

## Ask it about runs, plans and changes

With the tools of `tada mcp`, you can ask in the conversation that you already have:

| You ask | It reads |
| --- | --- |
| What waits for me, and why? | All that the page [Waiting for me](guide/runs.md#waiting-for-me) shows, and pauses |
| Why did this run fail? | The run, its steps, and what the gate that failed stored |
| What does this change do, and what was not checked? | The difference, the results of the gates, and the words of the agent |
| Go through this change with me | The same, next to the criteria of the item. This is a review by hand, and tada does not know about it unless you have it handed in. If you want to do it for each change of an item, choose [`by_hand`](guide/runs.md#choose-who-reviews-the-change) on its page |
| Keep what you found next to the change | Nothing. It hands its findings in, and the page of the run shows them as [advice](guide/decide.md#advice-from-an-assistant) |
| Let tada review this item | Nothing. It makes the [review policy](guide/runs.md#choose-who-reviews-the-change) of the item stricter, which costs money. Only where [an assistant may ask](guide/runs.md#choose-who-may-ask-for-a-review) |
| Let tada review this change, which waits for me | Nothing. It starts [a review](guide/decide.md#let-a-reviewer-look), which costs money, and the result waits for you. Only where an assistant may ask |
| Is this plan complete? | The items of the plan, its faults, and what it leaves out |
| Can I release this epic? | Each open item inside it and why one cannot be released, which look like [work that tada does not do](guide/backlog.md#work-that-tada-does-not-do) or like another item, what they will probably cost, the requests that hold it back or that tada will raise, and why nothing would begin now |

**It reads and prepares, and you decide on the pages.** Runs and the status are of all repositories, and the rest is of the repository of the checkout.

- **Look at the change yourself before you approve it.** The assistant reads text that an agent wrote, and such text can mislead it. Its summary does not replace the page.
- **A long answer is cut** at 48,000 characters, because Claude Code moves longer ones out of the conversation. The longest texts lose their middle, and the answer says where. The page of the change shows the whole difference.
- **What it reads goes to the provider of the assistant,** also the code in a difference. tada's [data level](architecture/README.md#system-context) of a repository does not limit your assistant.

## Decide on the page that it names

When you want to decide, the assistant gives you the address of the page: the release with the items already chosen, the run with its change, the plan, or the page with the request. **Opening it changes nothing. Only your click there does.** A "yes" in the conversation decides nothing either.

**A misled assistant can give you a wrong address,** or the right one with wrong words. So:

1. **Look at the address.** It must begin with the address at which you always open tada. If another page asks you to log in, close it.
2. **Decide by what the page shows,** and not by what the assistant said about it. The page of a release has every item with the text that the agents get. All that can be released is ticked, so take out what you do not want. The page of a request says what a yes frees.
3. **Expect the items that you spoke about.** An item more, or another repository, is a reason to ask why.

Unknown or hostile numbers in an address do nothing: the page shows them as text.

`api` tells the assistant where its pages are, from the setting [`web.url`](environments.md), so the address is right also if `TADA_API` is another one.

**A question of a run is the exception.** Tell the assistant your answer, such as "ten rows on a page". It passes the answer on, and the run goes on at once, without your click. The history names both of you.

- **tada sees only what the assistant sends.** If it misunderstood you or a text misled it, the agent works with a wrong answer. The gates and your merge on GitHub still come after it.
- **A yes to a plan stays yours,** on the page.
- If you want to answer yourself, say so to the assistant, or use the page.

**A server without pages has no address to give,** and the assistant says so. Changes can then be decided with [`tada approve` and `tada reject`](guide/decide.md#approve-or-reject) in your own session. Releases, plans and requests need the pages.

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

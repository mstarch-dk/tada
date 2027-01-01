# web/

The pages of tada (Think, Architect, Develop, Assure) for people: the backlog with its map, runs and their evidence, and the decision about a change. React and TypeScript, built with Vite. The client is generated from `proto/`.

```bash
make dev-app-up  # the pages are at http://localhost:8080, with the development login
make web-dev     # the same at http://localhost:5173, with every edit
make web-test    # types and tests
make web-build   # writes dist/, which api serves
make generate    # after a change in proto/: writes src/gen/
```

Nobody has to install Node: [node.sh](node.sh) runs npm in the pinned image. `api` serves the pages where `WEB_DIR` and `WEB_URL` are set ([ADR-0035](../docs/adr/0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md)).

## Rules

- **Text of an agent, a repository or a person is only text** (threat T12). Show it with `Text`, `Block` or `Source` from [text.tsx](src/text.tsx), or with `Formatted` from [markdown.tsx](src/markdown.tsx) if it is Markdown. Exact output, such as that of a gate or a command, stays in `Block`. Never use `dangerouslySetInnerHTML`, `innerHTML` or an address from such a text in `href` or `src`. [source.test.ts](src/source.test.ts) looks for these, and [App.test.tsx](src/App.test.tsx) shows hostile text on a page.
- **No inline scripts or styles, and nothing from another host.** The content security policy blocks them.
- **Gates, outcomes and evidence are shown as they come.** Do not make lists of known gates here.
- **The decision is about the tree on the page.** Do not load a newer one without the person asking for it.
- **A page that shows news by itself uses `useLive`,** and no timer of its own. Its rule `mayReplace` says what must not change under the eyes of a person. A form in which somebody writes or decides something on such a page calls `useHold`.
- **An address in a text of the backlog is no link.** Only item numbers and runs are links, and tada makes their addresses itself. In a choice or a label, where only a string can be, use `plain`.
- **Every write to the backlog names the version on the page.** When somebody was faster, the page says who changed what and keeps what the person wrote. It loads the newer version only when they ask for it. The release page loads it at once, and takes the mark from an item whose text changed.
- **Suggestions come from the items of the repository** (`ListItems`), not from `ListPeople`, which is only for admins. A field with suggestions also takes what is typed, and works when they could not be loaded.
- **What a person may do is decided by `api`.** The pages only hide what would be refused.
- **A new npm package needs a reason.** See [supply-chain.md](../docs/supply-chain.md#npm-packages).

## Files

| File | Shows |
| --- | --- |
| [lists.tsx](src/lists.tsx) | Runs; the repositories with a backlog, with the way to a new item, and the newest items of all |
| [waiting.tsx](src/waiting.tsx), [answer.tsx](src/answer.tsx) | What waits for a person in all repositories; the plan and the questions of a run with the form to answer, which the page of a run has too |
| [backlog.tsx](src/backlog.tsx), [map.tsx](src/map.tsx) | The backlog of a repository: what waits for a person, what frees the most, the map, and the list in which items are filtered and ordered, also as "My work" |
| [item.tsx](src/item.tsx), [edit.tsx](src/edit.tsx), [history.tsx](src/history.tsx) | One item with everything about it, and its changes |
| [bulk.tsx](src/bulk.tsx) | In the list: the milestone, priority and labels of several items at once |
| [newitem.tsx](src/newitem.tsx) | A new item, also as a sub-task, a blocker or a follow-up of another one; what became of the link between them, and trying it again |
| [proposals.tsx](src/proposals.tsx) | Acceptance criteria that a model proposes after a click: take over, change or drop each one |
| [quickadd.tsx](src/quickadd.tsx) | On the page of an item: several sub-tasks, title by title |
| [suggest.tsx](src/suggest.tsx) | No page: the text field with suggestions (`Combo`), the field with chosen values (`Several`), and the names that a repository uses |
| [mode.tsx](src/mode.tsx) | The three modes, and the control that changes one, for the pages of an item and of a run |
| [release.tsx](src/release.tsx), [releasecheck.tsx](src/releasecheck.tsx), [requests.tsx](src/requests.tsx) | Releasing items to tada, with the texts that the agents get, what fixed rules found in them, and the probable cost; a request and its answer |
| [planpage.tsx](src/planpage.tsx) | The plan of a specification: its faults, what each round of an agent changed, and the approval |
| [plan.ts](src/plan.ts) | No page, only functions: in which group an item is and why, where the map draws it, and the numbers for an order by hand |
| [run.tsx](src/run.tsx), [change.tsx](src/change.tsx) | One run, folded: what it needs now with the decision, what to look at first, what changed, checks and record. `attention` in `change.tsx` is the list of what to look at: a new thing that a person must not miss belongs there, and nowhere in a fold only |
| [evidence.tsx](src/evidence.tsx), [diff.tsx](src/diff.tsx) | What a gate stored; the difference |
| [checks.tsx](src/checks.tsx) | What tada can check in a repository: each language with its capabilities, and the required checks of GitHub that can still fail, which the page of a run has too. All words about a language come from `api` |
| [decision.tsx](src/decision.tsx) | Approval and rejection |
| [scoreboard.tsx](src/scoreboard.tsx) | Which models did which work, how much of it was accepted, and what that cost |
| [limits.tsx](src/limits.tsx) | The limits of runs. An administrator changes those with a ceiling |
| [assistants.tsx](src/assistants.tsx) | The tokens of the assistants of the person |
| [markdown.tsx](src/markdown.tsx) | No page: Markdown of agents and of the pull request as elements, and the closing note. `marked` only splits the text into tokens |
| [secrets.tsx](src/secrets.tsx) | The question before a text with a secret is stored, for every form at once. A new form needs nothing for it |
| [api.ts](src/api.ts) | The client, and loading |
| [live.tsx](src/live.tsx) | Looking for news by itself, for the page of a run and *Waiting for me*, and the notice when the page must not show it yet |

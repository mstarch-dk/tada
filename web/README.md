# web/

The pages of tada (Think, Architect, Develop, Assure) for people: work items and runs, the evidence of a run, and the decision about its change. React and TypeScript, built with Vite. The client is generated from `proto/`.

```bash
make dev-app-up  # the pages are at http://localhost:8080, with the development login
make web-dev     # the same at http://localhost:5173, with every edit
make web-test    # types and tests
make web-build   # writes dist/, which api serves
make generate    # after a change in proto/: writes src/gen/
```

Nobody has to install Node: [node.sh](node.sh) runs npm in the pinned image. `api` serves the pages where `WEB_DIR` and `WEB_URL` are set ([ADR-0035](../docs/adr/0035-api-serves-the-pages-and-keeps-the-session-in-a-cookie.md)).

## Rules

- **Text of an agent, a repository or a person is only text** (threat T12). Show it with `Text`, `Block` or `Source` from [text.tsx](src/text.tsx). Never use `dangerouslySetInnerHTML`, `innerHTML` or an address from such a text in `href` or `src`. [source.test.ts](src/source.test.ts) looks for these, and [App.test.tsx](src/App.test.tsx) shows hostile text on a page.
- **No inline scripts or styles, and nothing from another host.** The content security policy blocks them.
- **Gates, outcomes and evidence are shown as they come.** Do not make lists of known gates here.
- **The decision is about the tree on the page.** Do not load a newer one without the person asking for it.
- **What a person may do is decided by `api`.** The pages only hide what would be refused.
- **A new npm package needs a reason.** See [supply-chain.md](../docs/supply-chain.md#npm-packages).

## Files

| File | Shows |
| --- | --- |
| [lists.tsx](src/lists.tsx) | Runs and work items |
| [run.tsx](src/run.tsx) | One run: change, gates, findings, what was not checked, steps |
| [evidence.tsx](src/evidence.tsx), [diff.tsx](src/diff.tsx) | What a gate stored; the difference |
| [decision.tsx](src/decision.tsx) | Approval and rejection |
| [assistants.tsx](src/assistants.tsx) | The tokens of the assistants of the person |
| [api.ts](src/api.ts) | The client, and loading |

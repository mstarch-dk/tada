# internal/artifact

What the steps of a run hand to each other in tada (Think, Architect, Develop, Assure): typed, never changed, and readable only for a step whose definition names it. The reasons are in [ADR-0033](../../docs/adr/0033-a-step-gets-its-inputs-when-it-begins.md).

```go
store := &artifact.Store{Pool: pool, Objects: objects}

// The step has the status running. Fixes what it can read, and returns it.
inputs, err := store.Begin(ctx, step, agent.Inputs, agent.Trifecta.UntrustedContent)

// Any of them, and nothing else.
ref, content, err := store.Read(ctx, run, step, inputs[0].ID)

// Before the step ends.
diff := artifact.Diff{Base: base, Commit: commit, Tree: tree, Files: files}
diff.SetPatch(patch)
made, err := store.Write(ctx, step, diff)

// Content that an agent wrote itself, as JSON with "schema": 1.
made, err = store.WriteJSON(ctx, step, definition.ReviewFindings, text)

// The plan of an agent, which can leave out the version.
plan, err := artifact.ReadPlan(text, clean)
```

- **A `Ref` is for workflows.** It has the id, kind, hash, size and mark, but no content.
- **Everything can be repeated** after a crash. `Begin` returns the same inputs, also if there is a newer artifact by then, and `Write` with the same content returns the first one.
- **`WriteIn` writes in a transaction of yours,** such as the one that ends the step. Use it if a repeated step could make another content, as gates can.
- **A gate passes `false`** to `Begin`: it reads only its inputs, and inherits their mark. An agent passes what its definition says.
- **`work-item`, `answers` and `pr-feedback` are not in here,** because people write them. `Begin` accepts them, marks the step as untrusted and does not return them. The caller takes them from where they are.

## Errors

| Error | Meaning |
| --- | --- |
| `*InvalidError` | The content does not match its schema. The agent may see the text |
| `ErrWritten` | The step has written another content of this kind |
| `ErrRefused` | Not an input of this step. It does not say whether the artifact exists |
| `ErrNotBegun` | Nobody called `Begin` for this step |
| `ErrNotActive` | The run or the step is unknown or does not run |

## Access from a sandbox

`Handler` gives a sandbox the inputs of its step over HTTP. It takes run and step from the run token for the audience `artifacts`, which `runcreds.Credentials.ArtifactToken` has. It cannot write. **No service serves it yet,** so today no sandbox can reach an artifact.

## Change a schema

The schemas are in [schemas](schemas). The version is in the content and in the table. A new optional field needs no new version. For anything else, add `<kind>.v2.schema.json`, change `versions` in [schema.go](schema.go), and keep the old file: it describes what is stored already. A new kind also needs a line in the index `one_of_each_kind` and in `internal/definition`.

```bash
go test ./internal/artifact   # schemas
make artifacts-test           # the rest, on a throwaway Postgres and MinIO
```

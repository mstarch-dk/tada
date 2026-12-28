# internal/definition

Reads the definitions of tada (Think, Architect, Develop, Assure), and refuses those that are wrong or not safe. The language and what it leaves out are in [ADR-0030](../../docs/adr/0030-a-small-definition-language.md); each field is described in [definitions/schemas](../../definitions/schemas).

```go
set, err := definition.Load(definitions.Files, definition.Known)
```

An error has one line for each problem, and nothing is loaded when there is one:

```text
agents/implementer.yaml:12: trifecta-2: the role implementer may have no tool for the web, and none that writes to GitHub or an issue tracker: web/fetch
```

## Rules

| Rule | What it wants |
| --- | --- |
| `yaml` | One document, without anchors, aliases, tags or a key that is there twice |
| `schema` | The form that the JSON Schema of its kind describes |
| `name` | The name of the file, an ending that is read, and steps with different ids |
| `reference` | Agents, gates, prompts, guides, models, checks, tools and artifacts that exist. A prompt uses only inputs of its agent |
| `pass` | A rule in CEL that is true or false and reads only what the result of its check has: [results.go](../gates/rule/results.go) |
| `when` | A rule in CEL that says whether a gate applies. It reads only the work and the numbers of changed paths, and names only types of work that exist: [when.go](../gates/rule/when.go) |
| `tier` | A rule for the risk tier in CEL that reads only what tada measures in a change, [tier.go](../gates/rule/tier.go), and a second review only in a pipeline with a reviewer. The schema has no field that takes something away |
| `role` | At most the right on the repository that the [threat model](../../docs/threat-model.md#lethal-trifecta-per-agent-role) gives the role |
| `flow` | Inputs that an earlier step makes, a loop with a gate, questions that somebody answers, and an approval after the gates |
| `independence` | Models of different families where a role needs them, also as fallback. A model that is chosen at the start is checked there, by `Catalog.Independent` ([ADR-0043](../../docs/adr/0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md)) |
| `trifecta-1` to `trifecta-5` | The five rules of the threat model |

When a file has an error in its form, what refers to it is not judged. So a second error can appear after the first is repaired.

## Add something

- **A model, tool or role:** also in [catalog.go](catalog.go). For a tool, say honestly what it reads, whether a person marks what of it may be public, and whether its arguments leave the organisation. A run with a tool that reads other private data cannot start [without an approval](../../docs/admin/unattended.md): `ReadsElsewhere`.
- **A check:** see [internal/gates](../gates/README.md#add-a-gate).
- **A field:** in the schema, in [definition.go](definition.go), and in `testdata/good`, which uses the whole language.
- **A rule:** with a broken definition in `TestBroken`.

```bash
go test ./internal/definition
```

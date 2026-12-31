# definitions/

What tada (Think, Architect, Develop, Assure) may do, and how it is judged. The first five directories below are also in the repository `platform-config`, which the local seed makes from them. There, a change counts only when the owner has signed it ([runbook](../docs/runbooks/platform-config.md)). **Runs follow the signed version, and not the files here,** which are for the seed, tests and evals. The other directories are compiled into tada and change with an update.

`agents/`, `pipelines/`, `gates/`, `prompts/` and `guides/` are definitions in the language of [ADR-0030](../docs/adr/0030-a-small-definition-language.md), and `schemas/` describes each field. [internal/definition](../internal/definition/README.md) checks them in `make test`. The [gates](../internal/gates/README.md) decide by the rules in `gates/`. The pipeline `bugfix` is what [internal/pipeline](../internal/pipeline/README.md) runs. It takes its steps, gates, prompt and budgets from here. Its step `ask` is where a run [waits for a person](../internal/pipeline/README.md#a-run-that-waits-for-a-person), if it was started so. A budget can lower the limits in `run_controls`, and never raise them. The pipeline `planner` turns a specification into drafts and changes no code; `tada plan` starts it. `rework` changes such a plan after a request; `tada rework` starts it. The pipeline `work` is the general one for four types of work ([ADR-0039](../docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md)), with the agents `worker` and `reviewer`. The `worker` has a guide for each type: advice that it can read, and that no gate asks for. `tada start --type <type>` starts it by hand, as the default. Its change cannot be promoted yet. `tada eval` runs the reviewer on its own ([internal/review](../internal/review/README.md)).

`quarantine/` has the unstable tests of each repository, whose failure does not stop a change. Only a person changes a list; see [its README](quarantine/README.md).

`environments/` says for each repository which toolchains, system libraries, commands, services and date it needs; see [internal/environment](../internal/environment/README.md#add-a-repository).

`refused-files/` says how the types of work that tada refuses look in a change (R1, R2, R4 and R5 of [ADR-0006](../docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md)): `common.yaml` in every repository, and a file named after an environment for more. What cryptography looks like in each language (R5) is in its [provider](../docs/languages.md). The [gates](../internal/gates/README.md) read both lists.

`licences/` says which licences a new package may have: `common.yaml` in every repository, and a file named after an environment for more. Only a person changes it. See [the gates](../internal/gates/README.md#licences).

`package-age/` says how many days old a new version of a package must be: `common.yaml` in every repository, and a file named after an environment in place of it. Only a person changes it. See [the gates](../internal/gates/README.md#the-age-of-a-version).

`products/` says for each product on GitHub what its branch rules need to know: owner and required checks. [internal/protection](../internal/protection/README.md) makes the rules.

`protected-paths/` lists the files that no agent may change: `common.txt` in every repository, `tada.txt` also in this one, on Forgejo and on GitHub. After a change, run `make codeowners`, which writes `.github/CODEOWNERS`; `make test` fails when that was forgotten. See [ADR-0016](../docs/adr/0016-protected-paths-and-dogfooding-rules.md).

## Risk tiers

`tiers` in `pipelines/bugfix.yaml` and `pipelines/work.yaml` says how much attention a change needs. A person who approves sees the tier and the rule that set it, and so do the readers of the pull request.

```yaml
tiers:
  another_review: [high]
  rules:
    - {name: more_than_50_lines, tier: medium, when: change.lines > 50}
    - {name: sensitive_names, tier: high, paths: ["auth*", "payment*"]}
```

- **A rule has either `when` or `paths`.** `when` is CEL over what tada measures: `files`, `tests`, `docs`, `code`, `lines`, `packages`, `steering` (files that can change what the gates run, such as a `Makefile`) and `altered_tests`. `paths` are patterns like those of the protected paths.
- **The highest tier that matches counts.** If none matches, or a rule cannot be worked out, the tier is `high`.
- **`optional: true` on the step of a reviewer** lets the [review policy](../docs/guide/runs.md#choose-who-reviews-the-change) of an item leave it out. Only a step whose agent leaves nothing but `review-findings` can have it. Without the field, the reviewer looks at every change. So the signature of the owner covers that a review can be missing.
- **`another_review` names the tiers that get a second review.** It only adds. No field of a tier takes a gate, the reviewer or an approval away, and tada refuses a field that it does not know.
- **Both pipelines have the same rules.** Change them together; `make test` compares them.
- **The numbers and names are starting values,** and the names fit no repository exactly. Watch which changes get which tier, and correct them.
- **An older version of the definitions has no rules.** Then every change is `high`, and none gets a second review.

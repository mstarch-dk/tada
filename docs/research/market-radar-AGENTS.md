# AGENTS.md for market-radar (draft)

Draft for TASK-1.27. The text below the line is meant for the file `AGENTS.md` in market-radar. The owner decides whether to add it. It leaves out the parts of `CLAUDE.md` that concern using the app and the owner's own data.

---

# Market Radar: guide for coding agents

A local investing tool: Python (`src/radar`), a React interface (`web/`), Danish user guide (`guide/`).

## Commands

| Task | Command |
| --- | --- |
| Install | `uv sync --locked`, `pnpm -C web install --frozen-lockfile` |
| Tests for one file | `uv run pytest -q tests/test_<area>.py` |
| All tests (over 7 minutes) | `uv run pytest -q` |
| Lint, types, layers | `uv run ruff check`, `uv run mypy`, `uv run lint-imports` |
| Web | `pnpm -C web test`, `pnpm -C web build` |

Run the test file of the area while you work, and all tests once at the end.

## Rules

- **Missing data is missing, never 0.** A source that parses to nothing raises an error and keeps its cached copy.
- **Every fix comes with a test** that fails without it.
- **Tests never use the network.** Stand-ins are in `tests/fakes.py`, the synthetic market in `tests/world.py`. Never weaken the offline guard in `tests/conftest.py`.
- **Tests must pass on any date.** Pass a fixed `today=` where a function takes it. Remember weekends and the turn of the year.
- **Imports only go down the layers** in `pyproject.toml`. Move shared code down; do not add an exception.
- **Build paths from `radar.paths`,** never from the repository root.
- **Never commit personal data.** The repository is public.
- If you change a calculation or a data source, read `docs/data-conventions.md` first. For anything else in `src/`, read `docs/architecture.md`.
- If a user can see the change, update the chapter in `guide/` (in Danish) and run `uv run pytest -q tests/test_guide.py`.

## Do not change

`.github/`, the limits and contracts in `pyproject.toml`, and the recorded data folders in `tests/fixtures/homes/`.

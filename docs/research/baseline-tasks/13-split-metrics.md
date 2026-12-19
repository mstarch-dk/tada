# Split `metrics` in `signals/fundamentals.py`

`metrics` in `src/radar/signals/fundamentals.py` is the only function over the complexity limit of the linter. It carries `noqa: C901` with the comment "one block per metric; to split".

Split it into smaller functions, so that the `noqa` can be removed and `uv run ruff check` passes without changing the limit. Behaviour stays the same, including the order and text of the notes. The signature of `metrics` and the existing tests do not change.

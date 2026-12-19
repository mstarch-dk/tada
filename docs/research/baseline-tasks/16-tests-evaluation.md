# Add tests for the evaluation of proposals

`src/radar/propose/evaluation.py` has 93 % test coverage. Nine statements and eleven branches are never run.

Find them with `uv run pytest -q --cov=radar.propose.evaluation --cov-report=term-missing tests/test_propose.py` and add tests for the behaviour that matters there, such as an alternative that cannot be calculated. Every test checks a result, not only that the code runs. Change only files in `tests/`. If you find a bug, describe it in your final message and do not fix it.

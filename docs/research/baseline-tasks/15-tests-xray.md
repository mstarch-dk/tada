# Add tests for the X-ray

`src/radar/xray.py` has 92 % test coverage. Nine statements and eight branches are never run.

Find them with `uv run pytest -q --cov=radar.xray --cov-report=term-missing tests/test_xray.py` and add tests for the behaviour that matters there, such as notes about missing data. Every test checks a result, not only that the code runs. Change only files in `tests/`. If you find a bug, describe it in your final message and do not fix it.

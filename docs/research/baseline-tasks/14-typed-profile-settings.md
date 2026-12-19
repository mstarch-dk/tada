# Read the profile's settings through the checked model

`docs/architecture.md` says that code reads settings through `config.typed()`, and that the profile does not do so yet: its sections read `ProfileInputs.cfg`, the file as written. A misspelt key there fails only when the page is opened, and mypy cannot find it.

Change `src/radar/profile.py` so that its sections read the typed settings. Where a function that the profile calls takes a section as a dictionary, keep passing one. Behaviour stays the same, and the existing tests pass unchanged. Update the sentence in `docs/architecture.md`.

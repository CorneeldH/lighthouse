---
type: fixed
---
The `ruff-format-check` hook of the Python pack formats and auto-fixes an edited file only in a project that has a ruff config (`ruff.toml`, `.ruff.toml` or `[tool.ruff]` in `pyproject.toml`); in a repo on black it no longer rewrites the whole file, so `black --check` stays green. The blocking rules still run everywhere.

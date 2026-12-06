---
type: fixed
---
`lighthouse init` now warns when `[test_gate] command` runs `uv run pytest` but `pyproject.toml` gives `uv run` no pytest to start (not a dependency, only in a non-default group or an extra, or installed by nox or tox), and names a command that does run (#654).

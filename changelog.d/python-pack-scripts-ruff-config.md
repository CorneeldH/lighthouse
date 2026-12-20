---
type: fixed
---
`lighthouse init` with `pack/python` installs `.lighthouse/scripts/ruff.toml` next to the vendored scripts. Ruff takes the nearest config per file, so a repo with `select = ["ALL"]` or `fix = true` no longer flags or rewrites the scripts under `.lighthouse/`; the repo's own ruff config stays untouched, and `uninstall` removes the file again (#1041).

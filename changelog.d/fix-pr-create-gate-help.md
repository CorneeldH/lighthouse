---
type: fixed
---
`pr-create-gate` no longer blocks `lighthouse forge pr create --help`, `gh pr create --help` and `glab mr create --help` (also `-h`): a help call makes no PR, so there is no body to check.

---
type: added
---
`lighthouse init` installs a `lighthouse-secret-scan.yml` workflow that scans the commit range of a PR and of a push with the pinned gitleaks and the repo's `.gitleaks.toml`, and skips itself when the repo has no `.gitleaks.toml` (#669).

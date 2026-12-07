---
type: added
---
On `standard` and `strict`, `lighthouse init` now writes a block at the top of `.git/hooks/pre-push` that scans every push for secrets with gitleaks, over the commit range and the Entire checkpoints, and seeds a `.gitleaks.toml` when the repo has none. The scan needs gitleaks 8.30.1 on `PATH`; without it, or with another version, every push stops with `COULD NOT CHECK`, also to a local path. `level-check` warns when the block is missing; see `docs/secret-scan.md` (#618).

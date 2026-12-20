---
type: added
---
`[init] dependabot = false` in `lighthouse.toml` makes `lighthouse init` stop seeding `.github/dependabot.yml`, also on `init --upgrade`; `init` then reports `dependabot: skipped by lighthouse.toml`.

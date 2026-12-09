---
type: added
---
`lighthouse complexity check --require-tight` fails when a counter dropped below `complexity-baseline.toml`, so the PR that lowers the count also lowers the baseline with `lighthouse complexity tighten`. Lighthouse's own CI uses it; adopters add the flag to their CI step on `pull_request` (see `docs/complexity.md`).

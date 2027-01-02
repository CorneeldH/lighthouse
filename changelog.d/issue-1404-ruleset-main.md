---
type: internal
---
`main` gets a GitHub ruleset, kept in `.github/rulesets/main.json`: changes only through a PR with the checks `ci-ok`, `cla` and `dependency-review` green. `go run ./ci/ruleset apply` sets it, `check` compares it every week, and the release sync pushes as the App `paia-bot` (#1404).

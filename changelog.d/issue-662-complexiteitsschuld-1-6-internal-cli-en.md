---
type: internal
---
Split the functions of `internal/cli` and `internal/initcmd` that were over the complexity limit (gocyclo 20, gocognit 25) into smaller helpers, without changing behaviour (#662).

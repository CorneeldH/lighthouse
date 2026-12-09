---
type: internal
---
The CI jobs `go-test`, `secret-scan` and `go-e2e` run their `go test` step under a hostile `TMPDIR` and `GOTMPDIR` (a symlink whose path holds a space and a backslash), so a test that breaks on such a temp path fails in CI (#651).

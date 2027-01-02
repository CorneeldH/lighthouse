---
type: fixed
---
The race suite on `main` (`go-race`) no longer fails on the 10 minute limit of `go test`: the tests of `internal/dispatch` now run in parallel, and the limit per package is 20 minutes.

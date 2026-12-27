---
type: internal
---
One-off flinch trial for *Contract per onderdeel*: the contract of the Go package `internal/gate` as `contract/gate/` (README plus black-box tests through the exported API), the flinch tool itself stays outside go.mod, the pack and CI, while the contract tests run with `go test ./...` (#907).

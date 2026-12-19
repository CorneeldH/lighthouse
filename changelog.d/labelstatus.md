---
type: added
---
`[forge] status = "labels"` keeps the status of an issue in labels (`to-do`, `in-progress`, `controller`) instead of a board: `lighthouse tick`, `board-start`, `forge issue status`, triage and `serve` run without `[forge.board]`, `init --create-labels` creates the status labels, and the tick removes the status label of a closed issue. See "Labelstatus instead of a board" in `docs/getting-started.md`.

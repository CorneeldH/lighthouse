---
type: fixed
---
`lighthouse tick` no longer starts an issue on `Controller` that carries the `blocked_external` label. The issue waits there and starts by itself once the label is gone, for example the day after an `--until` date.

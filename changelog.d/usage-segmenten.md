---
type: fixed
---
`lighthouse usage` reads the `/usage` output again since it puts a segment such as `3h 1m of 5h` between `used` and `resets`; without that the meter stayed stale and the dispatcher deferred every run with `usage: not measured`.

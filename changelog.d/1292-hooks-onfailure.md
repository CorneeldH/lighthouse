---
type: fixed
---
A gating hook that runs out of time now blocks the call (Claude Code 2.1.295+) through `onFailure: "block"`; `bash-write-check pre` gets a timeout of 15 s and `bash-write-check post` blocks when pre left no trace; `check-hooks` explains a timeout (#1292).

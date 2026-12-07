---
type: fixed
---
`/lighthouse-write-pr` no longer refuses a PR when the commit gate stopped on an exit code the project listed in `test_gate.unchecked_exit_codes`; it reports "not checked" in `## Verification` (#685).

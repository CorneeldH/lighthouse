---
type: fixed
---
`lighthouse init` waarschuwt niet meer over de testgate als `commit-test-gate` uit staat. Bij een genegeerde `.claude/` (met of zonder slash, ook `/.claude`) noemt init de regels (`!.claude/`, `.claude/*`, `!.claude/<onderdeel>`) waarna `git check-ignore -q` stil is.

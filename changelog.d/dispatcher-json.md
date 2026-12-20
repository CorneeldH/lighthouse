---
type: added
---
`tick`, `run`, `triage` and `state show` now accept `--json`: one line of JSON with the result of the command, so an agent can read the dispatcher without parsing the text. The text output and the exit codes do not change.

---
type: added
---
`lighthouse architecture affected|closes`, `map check`, `imports check|baseline` and `lint check` take `--json` and print their findings in the shared envelope; baseline findings of `imports check` go to `details.baseline`, and exit codes are unchanged.

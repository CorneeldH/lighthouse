---
type: fixed
---
`lighthouse lint check` now also checks the `powershell` pack (pin in `.psscriptanalyzer-version`, settings, CI step with `-EnableExit`) and exits 3 for every pack without a checker instead of skipping it silently.

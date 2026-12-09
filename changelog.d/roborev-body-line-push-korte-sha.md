---
type: fixed
---
`lighthouse roborev-gate body-line --push` now finds a `done` push record with the short sha that `record --done` writes, also after fix commits, and gives the `roborev-lokaal` marker instead of "Roborev overgeslagen: geen reviewuitkomst vastgelegd"; like the workflow pusher, it counts an abbreviation of seven characters or more.

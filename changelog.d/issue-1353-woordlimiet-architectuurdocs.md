---
type: changed
---
`lighthouse architecture check` limits an architecture doc by words instead of lines: 1000 for the system doc, 5000 for an area doc, 7500 for `core`, and at most 150 words in a paragraph (tables and code blocks do not count). A full area doc can be split into part docs `<area>-<topic>.md` with `area: <area>` front matter, linked from the main doc. In a repo other than lighthouse itself a breach is a `warning:` note in this release, not a finding. See `docs/levende-docs.md`.

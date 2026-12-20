---
type: fixed
---
`lighthouse pins check --local` now measures agentsview at the `[agentsview] url` from `host.toml` before the `version_url` from `lighthouse.toml`, skips the pin with a non-error line when `enabled = false`, and names the URL and its source in an `error` line (#1038).

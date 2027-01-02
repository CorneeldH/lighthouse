---
type: added
---
`lighthouse init --policy <source>` and `[policy] source` and `ref` in `lighthouse.toml` refer to a policy repository, fetched per commit sha into a cache and checked for a `policy.toml` with `format = 1`, and `--policy-update` moves the ref to the newest commit (#969).

---
type: fixed
---
`lighthouse complexity` now reports a missing `npx` as `COULD NOT CHECK` instead of a hard error, the baseline loader is stricter (line numbers for quoted headers, inline tables and dotted keys, deterministic `unknown section` order, no negative numbers), and the Stop hooks also trigger on a turn that only changes `complexity-baseline.toml`.

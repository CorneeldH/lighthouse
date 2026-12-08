---
type: added
---
New command `lighthouse complexity check|show|tighten`: a function above the hard limit (cyclomatic 20, cognitive 25) is red, and the number of functions above 10 and 15 may not rise against `complexity-baseline.toml`; `//nolint` and `eslint-disable` do not exempt a function. The Stop hooks `go-complexity-gate` (pack `go`) and `node-complexity-gate` (pack `node`) measure the whole checkout at the end of a turn that touched Go or Node code, so existing debt above the hard limit blocks every such turn: after the upgrade, run `lighthouse complexity show`, fix the functions above the limit and run `lighthouse complexity tighten --init` (the gates are off at level `light`; see `docs/complexity.md`).

---
type: internal
---
CI now also runs the Go jobs for a PR that only touches `web/package.json`, such as a dependabot bump. A bump of a pin shared with the ESLint measurement set (`internal/complexity/eslint/measure/`) is red on that PR until the set follows, instead of on `main` after the merge.

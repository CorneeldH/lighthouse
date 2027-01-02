---
type: added
---
`lighthouse coconut-audit` now measures the mandatory PR sections (`evidence`, `no-issue`, `changelog-fragment`) with a Codex-judged sample of at most 5 merged PRs per section (from the last 92 days), and the tests from a gate-run history that `commitgate` writes to `lighthouse.db`. A part that cannot be measured (no Codex, no GitHub, no history yet) shows an `unmeasured` reason instead of 0. The decision issue names section candidates per `section:<name>#<pr>` as evidence for a human; nothing is switched off automatically.

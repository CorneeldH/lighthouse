---
type: fixed
---
`lighthouse usage codex` and `lighthouse codex-usage` read a Codex plan that has only a week window. The duration of a window now says which one it is, not its place in the answer. Without a session window `session` and `session_pct` are `null`, the review budget is decided on the week alone, and `GET /api/usage` and the Usage panel show the session as `absent`. Before, the live reading was refused and an old session log decided.

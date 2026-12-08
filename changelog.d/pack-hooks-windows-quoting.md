---
type: fixed
---
`lighthouse check-hooks` on native Windows starts a hook through Git Bash with each argument quoted the way Node quotes it, so a registered command such as `"$CLAUDE_PROJECT_DIR"/.claude/hooks/lighthouse/gofmt-check.sh` keeps its quotes instead of failing with `unexpected EOF`; the e2e tests start hooks the same way, and the go pack hooks run in `windows-measure` instead of being skipped (#578).

---
type: added
---
`lighthouse init --local` installs lighthouse so that `git status` stays empty: the instruction block goes to `CLAUDE.local.md`, the hooks to `.claude/settings.local.json`, and the other files are excluded through `.git/info/exclude`. `lighthouse uninstall` undoes it. Not yet covered: new linked worktrees, Codex and OpenCode (#1065).

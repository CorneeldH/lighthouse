---
type: added
---
In a new linked worktree of a local install, `lighthouse init --upgrade` lays the ignored lighthouse files down again (`lighthouse.toml`, hooks, skills, agents, `CLAUDE.local.md`, `.claude/settings.local.json`) without a conflict, and `lighthouse-start-issue` runs it for you; `git status` stays empty (#1065).

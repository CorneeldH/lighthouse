---
type: fixed
---
`lighthouse init` now adds the worktree root (`[worktree] root`, by default `/.claude/worktrees/`) to `.gitignore` when it lies inside the repository and git does not ignore it yet, so the main checkout shows no `?? .claude/worktrees/` after the first worktree. `lighthouse uninstall` removes the rule again.

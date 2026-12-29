---
type: added
---
Scratchpads of Claude Code can live on disk instead of tmpfs: `lighthouse tick` warns when they are on tmpfs and names the `CLAUDE_CODE_TMPDIR` setting that fixes it, local controller runs write to `~/.cache/lighthouse/scratch`, and a kenn-forge profile does with `scratch_tmpdir = true` in `host.toml`. The tick removes the directories of ended sessions there after 3 days without a change.

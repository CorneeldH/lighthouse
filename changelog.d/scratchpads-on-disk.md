---
type: added
---
Scratchpads of Claude Code on the host now live on disk instead of tmpfs: a controller run on the host writes its scratchpad to disk (an interactive session only with the user's own `CLAUDE_CODE_TMPDIR` setting), and `lighthouse tick` warns about tmpfs scratchpads and cleans up the directories of dead controller runs after 3 days.

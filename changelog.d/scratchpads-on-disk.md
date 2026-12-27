---
type: added
---
Scratchpads of Claude Code now live on disk instead of tmpfs: a controller run writes its scratchpad to disk, `lighthouse tick` warns about tmpfs scratchpads and cleans up stale ones after 3 days.

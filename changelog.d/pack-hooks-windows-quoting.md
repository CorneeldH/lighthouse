---
type: fixed
---
The e2e tests start a hook through `bash -c` with a quoted argv[0] on native Windows, so the registered command `"$CLAUDE_PROJECT_DIR"/…` keeps its quotes there, and the go and shell pack hooks run in `windows-measure` instead of being skipped (#578).

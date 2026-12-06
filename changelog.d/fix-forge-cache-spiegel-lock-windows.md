---
type: fixed
---
On Windows, the forge cache and the transcript mirror no longer block deleting files: `forgecache.Lazy` has a `Close` that every command calls at its end, and `RemoveMirror` releases the lock before it removes the lock file and the directory (#569).

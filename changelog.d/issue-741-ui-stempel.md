---
type: added
---
A binary built from a clone now reports when its embedded web UI does not match `web/` of that build: the UI build writes a stamp (`ui-build.json`), `/api/health` and `lighthouse version` show the UI commit and status (`ok`, `stale`, `unknown`, `release`), `lighthouse serve` logs a warning and the UI shows a banner on `stale`.

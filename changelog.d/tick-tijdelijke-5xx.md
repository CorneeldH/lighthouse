---
type: fixed
---
A forge read that gets a 502, 503 or 504 is retried once; when that fails too, `lighthouse tick` skips only that repo and exits 0 instead of 1.

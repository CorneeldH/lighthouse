---
type: added
---
`lighthouse serve` now sends security headers. Every response carries `X-Content-Type-Options: nosniff` and `Referrer-Policy: same-origin`, and the page carries a `Content-Security-Policy` that allows only its own files and the inline theme script (by hash), with no framing. The page `/api/docs` is removed: it loaded scripts from `unpkg.com` on the origin of the write API; `/api/openapi` and `/api/schemas` stay. See the *Security headers* flow in `docs/architecture/server.md`.

---
type: added
---
The Milestones view of `lighthouse serve` shows suggestions for the backlog: which issue fits an open milestone, which issues would make a new milestone and which look obsolete. A read-only judgment makes them, daily through the new job `backlog-suggest` (a `[[schedule]]` block, set once the host knows the job) or on demand with the button *Judge now*, `lighthouse backlog judge` and `POST /api/backlog/judge`; `lighthouse backlog suggestions` and `GET /api/backlog/suggestions` read the last valid judgment. Nothing is written to the forge. For the button, `~/.claude` and `~/.claude.json` may need to be writable for the unit, which `docs/install.md` leaves to the operator.

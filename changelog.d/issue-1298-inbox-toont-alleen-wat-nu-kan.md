---
type: changed
---
The Inbox shows only what can be done now. The stacks are *Needs action now* and *Needs session now*; a blocked issue stays out and is counted per stack (`needs_action_blocked`, `needs_session_blocked`), except that an open question or a reached `check_on` date breaks the block for *needs_action*. `lighthouse inbox` and `GET /api/inbox` take `--milestone yes|no` and `--priority yes|no` (`milestone=` and `priority=`), sort by priority weight, and the milestone focus is gone. `needs_action` and a block label now stand side by side and no `pending_action` marker is written any more; `lighthouse state restore` only converts an old marker. Priorities shows the block sign on a blocked `needs_action`. See `docs/architecture/server.md` and `docs/developer/labels.md`.

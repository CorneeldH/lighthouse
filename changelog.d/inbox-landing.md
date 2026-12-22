---
type: added
---
The first tab of the `lighthouse serve` UI is now the Inbox: the stacks *Needs action* and *Needs session* show what waits on you, and the Machine strip under them holds the former Controller blocks (brake faults, running, parked, queue, night, to clean up, scheduled failures), one to open at a time. `GET /api/inbox` and the new command `lighthouse inbox` serve the same two stacks; `#controller` still lands on the Inbox.

---
type: changed
---
`needs_action` and a block label (`blocked_issue`, `blocked_external`) now exclude each other: the question is *can the human do this now?* `lighthouse state label` and `lighthouse state return` with a block remove `needs_action` and save the action in a marker comment; once no block label is left, the unblock lane, the tick's unpark and the new `lighthouse state restore <nr>` put `needs_action` back. `lighthouse state label <nr> needs_action` lifts a block. A `blocked_by` relation may stay next to `needs_action`, and an issue in *needs action* (label or open question) no longer shows the blocked flag; `needs_session` next to a block is unchanged (#1151).

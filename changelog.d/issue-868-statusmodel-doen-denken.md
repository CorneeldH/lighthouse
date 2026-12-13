---
type: changed
---
The statuses *needs mind* and *needs hands* are now *needs session* and *needs action*: the `[labels]` keys are `needs_session` and `needs_action` (default labels `needs-session` and `needs-action`), and `lighthouse ask --need` takes `decide|do` instead of `mind|hands`; a `lighthouse.toml` with an old key is refused with the name of the migration command. `lighthouse labels migrate --stage files|forge` renames the two labels in place on the forge, so every issue keeps its label, and rewrites the taxonomy file and `[labels]`; old Question and Investigated comments stay readable (#868).

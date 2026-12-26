---
type: fixed
---
A controller run with `--permission-mode auto` no longer hangs on Claude Code's "Teach auto mode about your environment?" dialog: `init` sets `skillOverrides["auto-mode-setup"] = "off"` in `.claude/settings.json` unless the project already has a value for it.

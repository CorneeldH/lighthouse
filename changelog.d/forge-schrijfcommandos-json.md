---
type: changed
---
The thirteen `lighthouse forge` write commands now accept `--json`: `issue create`, `issue edit`, `issue comment`, `pr comment`, `pr create`, `milestone create`, `milestone edit` and `advisory create` print the created or changed object on one line; `issue close`, `issue reopen`, `issue block` and `label create` print a minimal object (for example `{"number":7,"state":"closed"}`) because the forge returns nothing, and `visibility` wraps its single value as `{"visibility":"…"}`. Text output and exit codes stay the same; on a partly failed `pr create` the same object goes to stdout and the `created …` line stays on stderr. `docs/cli-inventory.md` now shows the flag for these commands.

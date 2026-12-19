---
type: fixed
---
De plan- en spec-review zetten hun rondebestanden in `.lighthouse/work/<kind>-review/` van de repo, niet meer onder `TMPDIR`. Een controller-run leest ze daardoor zonder permissievraag.

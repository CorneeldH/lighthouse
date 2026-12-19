---
type: fixed
---
The plan and spec reviews keep their round files in `.lighthouse/work/<kind>-review/` inside the repository instead of under `TMPDIR`, so a controller run reads them without a permission prompt.

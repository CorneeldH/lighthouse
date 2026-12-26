---
type: fixed
---
A run whose unit is gone (for example after an OOM kill) is now taken back in the same tick and frees its slot, instead of holding it for an hour; the return names the cause and the unit's limit. `host.toml` gains `[dispatch] memory_max_gb`, which is passed to the run's unit, and the docs explain how it relates to `reserve_per_run_gb` and `slots`.

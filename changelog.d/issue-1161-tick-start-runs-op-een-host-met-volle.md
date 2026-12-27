---
type: added
---
The tick defers starts and resumes while the host memory pressure (PSI `full` avg60 in `/proc/pressure/memory`) is at or above `dispatch.max_mem_pressure_pct` (default 5.0, `0` switches it off); a host without a readable PSI file is not braked.

---
type: added
---
The tick defers starts and resumes while the host CPU pressure (PSI `some` avg60 in `/proc/pressure/cpu`) is at or above `dispatch.max_cpu_pressure_pct` (default 25.0, `0` switches it off); a host without a readable PSI file is not braked, and a running run is never slowed.

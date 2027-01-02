---
type: changed
---
The release train now cuts every day instead of every week: the first run of a UTC day that has releasable fragments cuts `release/v0.JJMMDD` and ships it after the soak as `v0.JJMMDD.PATCH` (for example `v0.270104.0` for the cut of 4 January 2027). The soak of seven days on the dev channel stays.

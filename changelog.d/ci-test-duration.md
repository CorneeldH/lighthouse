---
type: added
---
The new scheduled job `ci-test-duration` watches the duration of the CI test jobs: when the median of the last 5 successful runs on the default branch is over `ci.test_duration_warn_minutes` (default 4, `"inf"` switches it off), it opens one issue per job with the label `ci-test-duration` and updates that issue on the next overrun. `ci.test_job_names` names the jobs to watch. See `docs/tick.md`, *Job `ci-test-duration`*.

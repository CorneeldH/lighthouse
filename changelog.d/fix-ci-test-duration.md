---
type: fixed
---
The scheduled job `ci-test-duration` watches every CI job that runs tests, whatever its name: it reads the test commands (`go test`, `pytest`, `npm run e2e` and the like) from `.github/workflows/`. Before, only a job with `test` in its name counted. A job with too few runs on the default branch is now measured on the runs of merged pull requests, per job; before, one test job on the default branch hid every job that runs only on pull requests. `ci.test_job_names` still selects exact names. See `docs/tick.md`, *Job `ci-test-duration`*.

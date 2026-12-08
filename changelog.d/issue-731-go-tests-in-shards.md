---
type: changed
---
The macOS and Windows Go tests now run in five parallel shards (`ci/go-shard.sh`), and the Windows measure workflow runs the pwsh and e2e tests as separate jobs with a summary job.

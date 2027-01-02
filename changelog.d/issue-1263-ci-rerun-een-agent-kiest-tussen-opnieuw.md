---
type: added
---
`ci-rerun` accepts `decider = "agent"`: a judge reads the failed job's log and reruns a flaky job or starts fix-pr, with at most three reruns and three fix-pr runs per PR, and asks you when it cannot tell (#1263). It needs `[dispatch.question_judge]` or `[dispatch.judges.ci-rerun]` in `host.toml`.

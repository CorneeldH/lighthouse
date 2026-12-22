---
type: added
---
The workflow route has three decision points (`workflow-push`, `workflow-merge`, `decisions-change`) whose decider (`rule`, `agent` or `human`) a repository sets in `[decisions]` of its `lighthouse.toml`; a human `no` now becomes a Herstel or a fix-pr run, and a PR that widens `[decisions]` waits for a human `yes`. Use a lighthouse token that is a separate GitHub login from the human who answers.

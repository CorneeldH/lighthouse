---
type: changed
---
The merge step of `push-workflows --merge` now measures what the squash brings into main and compares it per path with what was reviewed: a workflow that lands differently becomes a new review under `workflow-merge` (a Question when the reviewers do not all approve) instead of a refusal, a failure it could not check gets a second attempt, and a `yes` is bound to the main the Question showed (#807).

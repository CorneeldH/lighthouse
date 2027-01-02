---
type: added
---
Automatically created PRs (Dependabot, release, scheduled, pins) can merge through the decision point `merge-auto`, configured per kind in `[decisions.merge-auto.<kind>]`; `[decisions.merge] decider = "human"` lets a repo ask a human before a green own PR merges. The answer is bound to the PR head the Question named, and every decision is recorded as a comment on the PR and in the new table `pr_decisions` (#813). See `docs/tick.md`.

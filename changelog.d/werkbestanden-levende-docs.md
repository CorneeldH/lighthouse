---
type: changed
---
Spec and plan are now work files in `.lighthouse/work/{specs,plans}/` that git ignores, posted to the issue as a version chain (`lighthouse post-artefact`, restored by `post-artefact fetch`, trusted authors only); `init --upgrade` writes the ignore rule and `paths.specs`/`paths.plans`. `lighthouse architecture affected` checks that every touched area has its doc in the PR. The minimal binary version for chains with work files is the release of this PR, for nodes too: the relocate request has a new `File` field, and an older node answers 422, so the start becomes `start_failed`.

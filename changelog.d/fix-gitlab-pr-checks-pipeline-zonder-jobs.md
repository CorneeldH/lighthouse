---
type: fixed
---
`lighthouse forge pr checks` on GitLab now shows a pipeline that fails before its jobs (for example an error in `.gitlab-ci.yml`) as one `pipeline` check with bucket `fail` and the pipeline link, instead of `[]` (#678).

---
type: fix
---
`lighthouse forge pr checks` toont op GitLab een pipeline die faalt vóór de jobs (bijvoorbeeld een fout in `.gitlab-ci.yml`) nu als één check `pipeline` met bucket `fail` en de link naar de pipeline, in plaats van `[]` (#678).

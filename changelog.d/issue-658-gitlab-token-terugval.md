---
type: changed
---
On GitLab, lighthouse now finds a token without `GITLAB_TOKEN` in the environment: it asks `glab auth git-credential get`, then `git credential fill` for the `[forge] host`, as it asks `gh auth token` on GitHub. (#658)

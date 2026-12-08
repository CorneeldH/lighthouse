---
type: fixed
---
The roborev gate picks `claude-code` as the fallback review agent only when `claude auth status` says claude is logged in. In the run devcontainer Claude Code removes its OAuth token from the environment of its Bash tool, so a nested claude had no login and the review failed at once with `Review Failed`, without a reason. The gate now skips with `claude niet ingelogd (claude auth status: exit 1)` instead (#750).

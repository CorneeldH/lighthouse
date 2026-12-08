---
type: fixed
---
The pre-push secret scan now picks its binary like `run.sh`: the checkout binary only when `.lighthouse/bin/stamp` is HEAD and there is no `.lighthouse/bin/use-path`, otherwise `lighthouse` on the PATH. A stale checkout binary is the last resort, and its `COULD NOT CHECK` names the rebuild command.

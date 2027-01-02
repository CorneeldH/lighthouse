---
type: added
---
Plan and spec reviews through Codex now get tokens and an estimated cost in telemetry: when the local OTel collector is on and running, `lighthouse review-run` starts Codex with OTel pointed at it, and the review skills pass the issue with the new `--issue` flag. The price table gains the review model `gpt-6.3-astra`, cached Codex tokens are no longer counted twice as input, and the Coverage line `review_costs` is measured once a priced Codex review row exists (#824).

---
type: fixed
---
`lighthouse telemetry collect` estimates a cost for `claude-fable-5-2` and `claude-haiku-5-5`: both are now in `internal/telemetry/prices.toml`. For Haiku the table holds the rate for prompts up to 100,000 tokens, so a longer prompt is underestimated. Run `lighthouse telemetry collect` once without `--since-last` to fill the cost of earlier rows (#584).

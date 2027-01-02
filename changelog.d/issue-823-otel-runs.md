---
type: added
---
A run that tick starts on this host now exports its issue, run, chain part and lane as OTel resource attributes, with one trace id per run, when `[otel_collector]` is enabled; run `lighthouse init` (without `--upgrade`) to let a running collector keep `lighthouse.lane`. See `docs/tick.md`.

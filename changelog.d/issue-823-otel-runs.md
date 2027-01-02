---
type: added
---
A run that tick starts on this host now exports its issue, run, chain part and lane as OTel resource attributes, with one trace id per run, when `[otel_collector]` is enabled; run `lighthouse init` (without `--upgrade`) and restart the collector (`systemctl --user restart lighthouse-otelcol.service`) to let a running collector keep `lighthouse.lane`. See `docs/tick.md`.

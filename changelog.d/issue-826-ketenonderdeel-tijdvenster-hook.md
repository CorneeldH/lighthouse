---
type: added
---
The new hook `session-chain-check` records the chain skill and branch of a Claude Code session, and the OTel pass of `telemetry collect` divides the usage of that session into time windows per chain part. The Components tab now counts interactive plan and spec reviews and shows `review_cost` for them (usage is stored per chain part, migration 0047), and Coverage reports sessions without a chain skill as `sessions_no_chain_skill`. The hub sync protocol goes to `ProtocolVersion` 2: a hub and a machine on different versions refuse each other with a 409 until both are upgraded (#826).

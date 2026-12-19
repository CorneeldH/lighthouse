---
type: added
---
De database heeft tabellen voor getypeerde score-records (een registratie van namen en de records zelf) en `telemetry.RecordScore` schrijft ze idempotent, zodat een nieuw signaal geen eigen tabel nodig heeft.

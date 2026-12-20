---
type: added
---
De ontwerpmetingen meten nu ook importlagen: contracten in `[[design_metrics.contracts]]` (`kind = "layers"`, een laag importeert alleen lagen eronder, of `kind = "forbidden"`) worden bij elke ronde getoetst voor Go, JS/TS en Python. `lighthouse design-metrics measure` en de job `design-metrics` schrijven `design.imports.violations` per contract als score-record en tonen het aantal overtredingen in `report` en in het beslisissue; zonder contracten staat de as op *geen contracten*. De Go-importparse is verhuisd naar het gedeelde package `internal/importparse`.

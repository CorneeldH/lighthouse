---
type: fixed
---
De imports-gates (`python-`, `go-` en `node-imports-gate`) blokkeren niet meer direct na de eerste `lighthouse init` op ongedeclareerde imports die er al waren. `lighthouse init` legt ze vast in `.lighthouse/imports-baseline.toml` (ook los te schrijven met `lighthouse imports baseline`); de melding noemt elke bevinding `[baseline]` of `[new]` en alleen een nieuwe blokkeert.

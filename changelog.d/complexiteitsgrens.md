---
type: added
---
Nieuw commando `lighthouse complexity check|show|tighten`: een functie boven de harde grens (cyclomatisch 20, cognitief 25) is rood, en het aantal functies boven 10 en 15 mag niet stijgen ten opzichte van `complexity-baseline.toml`. `//nolint` en `eslint-disable` helpen niet. De Stop-hooks `go-complexity-gate` (pack `go`) en `node-complexity-gate` (pack `node`) blokkeren een beurt die zo'n functie achterlaat; op het level `light` staan ze uit. Zie `docs/complexity.md`.

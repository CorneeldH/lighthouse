---
type: added
---
Nieuw commando `lighthouse complexity check|show|tighten`: een functie boven de harde grens (cyclomatisch 20, cognitief 25) is rood, en het aantal functies boven 10 en 15 mag niet stijgen ten opzichte van `complexity-baseline.toml`. `//nolint` en `eslint-disable` helpen niet. Zie `docs/complexity.md`.

---
type: added
---
`lighthouse complexity` heeft een derde as, `repeated_strings`, voor Go en Node (en daarmee Expo): het aantal herhaalde string-literals, dat niet mag stijgen en dat `//nolint` of `eslint-disable` niet verbergt. Een bestaande baseline krijgt de sleutel met eerst `lighthouse init --upgrade` en dan `lighthouse complexity tighten`; tot dan is een ontbrekende sleutel een hint, geen rood. De Node-meting vraagt eslint 8.57 of nieuwer: met een oudere eslint is deze as `COULD NOT CHECK`, dus `check` geeft exit 3, de workflow `lighthouse-node-complexity` is rood en `tighten` weigert; werk eslint bij (bijvoorbeeld door een verouderde Expo SDK bij te werken), zie `docs/complexity.md`.

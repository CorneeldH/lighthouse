---
type: added
---
Een catalogus van alle onderdelen (`catalog.json`) en perspectieven die ernaar verwijzen: `[[map]]`-blokken in `lighthouse.toml` beschrijven ze. `lighthouse map check` vergelijkt catalogus en perspectieven met de code (geen netwerk, geen model) en `lighthouse map generate` vult wat ontbreekt en de velden die uit de code volgen; CI draait de check op elke PR.

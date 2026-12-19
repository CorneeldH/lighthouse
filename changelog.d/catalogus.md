---
type: added
---
Een catalogus van alle onderdelen (`catalog.json`) en perspectieven die ernaar verwijzen: `[[map]]`-blokken in `lighthouse.toml` beschrijven ze. `lighthouse map check` vergelijkt catalogus en perspectieven met de code (geen netwerk, geen model) en `lighthouse map generate` vult wat ontbreekt en de velden die uit de code volgen; CI draait de check op elke PR.

De nieuwe geplande job `map-review` legt wekelijks `what` en `why` van de catalogus tegen de code achter elke `ref` en past alleen die tekst aan, voor de items waarvan de code veranderde (hoogstens `max_items` per run, de rest in de volgende). Een item dat niet te herstellen is komt in een beslisissue. Zie `docs/tick.md`, *Job `map-review`*.

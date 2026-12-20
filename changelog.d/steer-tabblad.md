---
type: added
---
Het tabblad *Levels* van `lighthouse serve` heet nu *Steer* (`#levels` stuurt door naar `#steer`) en toont per component de stand, het logboek van elke machine en wat het component voorkomt. `lighthouse steer [--json]` geeft hetzelfde rapport op de command line. Op een hub komen de regels van alle machines uit de hub-database.

Elk component en elke vlag in de `levels.toml` van een pack heeft nu een Engelse zin onder `[prevents]`. `lighthouse check-instructions` controleert dat elke zin letterlijk in de kolom *Problem it prevents* van `docs/levels.md` staat.

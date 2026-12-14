---
type: added
---
`lighthouse init` biedt agentsview aan als optionele integratie: het zoekt een draaiende agentsview, schrijft `[agentsview]` en `[dispatch] transcript_url` in `host.toml` (`--agentsview-url` kiest een andere URL; een nee wordt onthouden en `init --upgrade` vraagt niets). `host-check` waarschuwt als agentsview aan staat maar niet bereikbaar is, `pins check` meet zijn versie via `[pins.agentsview]` met `version_url`, en een node meldt zijn eigen `transcript_url` in `GET /api/node/v1/info`, zodat ook een run op een node een transcript-link krijgt; zonder sjabloon staat er `transcript: geen link beschikbaar voor deze node`. Een oudere binary kent alleen de sleutel `[dispatch] transcript_url` niet (#624): zet die pas nadat de nieuwe binary er staat.

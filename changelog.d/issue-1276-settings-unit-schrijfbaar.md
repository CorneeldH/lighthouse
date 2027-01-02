---
type: fixed
---
`lighthouse serve` onder de meegeleverde systemd-unit kan de instellingen-PR weer verversen en wijzigen. De unit opent `~/.config/lighthouse` (voor `host.toml`), `docs/install.md` beschrijft in *Let serve write the settings round* hoe een drop-in de checkouts van je repo's opent. Is een checkout voor `serve` niet schrijfbaar, dan antwoorden de instellingen-endpoints met een 409 die de map en de oplossing noemt, en staat de melding één keer per repo per start in de journal in plaats van elke 5 minuten.

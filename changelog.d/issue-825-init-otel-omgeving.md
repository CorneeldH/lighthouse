---
type: added
---
`lighthouse init` zet, als de lokale OTel-collector aan staat, ook de omgeving waarmee Claude Code zijn telemetrie ernaartoe stuurt: `CLAUDE_CODE_ENABLE_TELEMETRY`, de OTLP-sleutels en `OTEL_RESOURCE_ATTRIBUTES` met `lighthouse.repo` in `.claude/settings.json`, na één vraag (`claude_env` in `host.toml`). Een eigen `OTEL_RESOURCE_ATTRIBUTES` van de gebruiker wordt samengevoegd en komt alleen in `.claude/settings.local.json`, en alleen als git dat bestand negeert. Een bestaand endpoint wordt nooit stil vervangen: het moet eerst `forward` zijn. `init --upgrade` en `uninstall` herkennen wat init schreef aan `[otel_blocks]` in `created.toml` en laten een met de hand aangepaste waarde staan met `kept:`.

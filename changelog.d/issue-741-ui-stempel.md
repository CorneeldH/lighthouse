---
type: added
---
Een binary die uit een clone is gebouwd meldt het nu als de ingebouwde web-UI niet bij `web/` van die build hoort: de UI-build schrijft een stempel (`ui-build.json`), `/api/health` en `lighthouse version` tonen de UI-commit en -status (`ok`, `stale`, `unknown`, `release`), `lighthouse serve` logt een waarschuwing en de UI toont een banner bij `stale`.

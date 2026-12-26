---
type: changed
---
Priorities en Inbox laden per repo: één falende of trage repo verbergt de andere niet meer. `/api/priorities` en `/api/inbox` geven een regel per repo in `sources` (`off`, `failed`, `loading`, `ready`, met `error` en `built_at`), houden na een mislukte bouw de laatste goede data, en lezen alleen het geheugen. De pagina toont per repo een regel bij een fout of laden en kiest repo's via `?repos=` en `?hidden=`. De forge-aanroepen van `serve` hebben een plafond (8 per repo, 16 samen) en 10 s per aanroep; `lighthouse priorities` en `lighthouse inbox` lezen repo's parallel en hebben dezelfde `sources` in `--json`. `/api/questions` en `/api/returned` blijven streng.

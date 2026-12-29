---
type: changed
---
De installatiegids voor agents vraagt het niveau nu altijd als eigen keuze, vóór de eerste dry run (`--level`), met de aanbeveling van `lighthouse history` of `light`. Ontbrekende tools en Superpowers vraagt de gids pas na de dry run, uit de `missing dependency:`-regels; Codex alleen op `strict`, de testgate vanaf `standard`, de labels alleen op `light`. `docs/getting-started.md` heeft een installatietabel per tool en OS, met `pwsh`, `PSScriptAnalyzer`, `osv-scanner`, `gitleaks` en een stap voor de Store-stub van `python3` op Windows. De CI-job `guide-init` doorloopt de gidsstappen op Linux en Windows, en tests koppelen de gids aan de niveaus en elke vereiste tool aan een installatiecommando per OS.

---
type: fixed
---
Een run waarvan de unit weg is (bijvoorbeeld door een OOM-kill) komt in dezelfde tick terug en geeft zijn slot vrij, in plaats van een uur te wachten, en de teruggave noemt de oorzaak en de limiet van de unit. `host.toml` kent `[dispatch] memory_max_gb`, dat in de carrier meegaat; de documentatie legt uit hoe het samenhangt met `reserve_per_run_gb` en `slots`.

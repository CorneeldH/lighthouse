---
type: added
---
De ontwerpmetingen meten nu ook duplicatie: `lighthouse design-metrics measure` en de job `design-metrics` tellen klonen op genormaliseerde regels (instelbaar in `[design_metrics.duplication]`, `window` en `min_chars`), schrijven `design.duplication.{ratio,lines,clones}` als score-records en tonen de ratio in `report` en in het beslisissue.

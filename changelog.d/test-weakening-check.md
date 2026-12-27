---
type: added
---
De hook `test-weakening-check` meldt na een commit een verwijderde of overgeslagen test, een versoepelde testconfiguratie, een inline onderdrukking of een `fix` zonder test; hij blokkeert nooit en staat op `log` in `light`, `standard` en `strict`. De regels van een controller-run komen na de volgende `lighthouse tick` in het logboek van de repo.

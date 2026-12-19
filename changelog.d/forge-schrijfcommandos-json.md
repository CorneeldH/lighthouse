---
type: changed
---
De dertien `lighthouse forge`-schrijfcommando's hebben nu `--json`: `issue create`, `issue edit`, `issue comment`, `pr comment`, `pr create`, `milestone create`, `milestone edit` en `advisory create` printen het aangemaakte of gewijzigde object op één regel; `issue close`, `issue reopen`, `issue block` en `label create` geven een minimaal object (bijvoorbeeld `{"number":7,"state":"closed"}`), omdat de forge niets teruggeeft, en `visibility` verpakt zijn ene waarde als `{"visibility":"…"}`. Tekstuitvoer en exitcodes blijven gelijk; bij `pr create` met een deels mislukte uitvoer staat hetzelfde object op stdout en blijft de `created …`-regel op stderr. `docs/cli-inventory.md` toont de flag nu voor deze commando's.

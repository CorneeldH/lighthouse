---
type: added
---
`lighthouse design-metrics measure --json` en `design-metrics report --json` geven dezelfde waarden als de tekst als één regel JSON op stdout. `measure` geeft per as `axis`, `status`, `reason`, `head` (`null` zonder kopwaarde) en `detail`, en slaat de handmatige ronde op zoals zonder `--json`. `report` geeft `latest` (de nieuwste geplande ronde), per as de kopwaarde met `previous`, `diff` en `diff_unit` (`percent` of `absolute`) plus de waarden van die as, en `manual` voor een handmatige ronde die nieuwer is. Tekstuitvoer en exitcodes blijven gelijk; `docs/cli-inventory.md` wijst beide commando's nu aan als flag.

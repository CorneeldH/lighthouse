# Gevoelige verwijzingen

`lighthouse sensitive-refs check` meldt verwijzingen naar concrete partijen, machines en
accounts in getrackte bestanden: patronen uit `.sensitive-refs.toml` in de repo-root (via
gitleaks) en namen uit een lijst buiten de repo.

## Wat de uitvoer toont

Per treffer één regel `pad:regel: soort`, nooit de waarde of de regel zelf. Bevat het pad een
naam uit de lijst (in de bestandsnaam of in een map), dan staat er `(path hidden)` in plaats van
het pad, op elke treffer in dat bestand, patroontreffers incluis. Een treffer op het pad zelf
heeft regel `0`.

Het pad wordt verborgen zodra de naam er ergens in staat, hoofdletterongevoelig en als deel van
een woord (`acme_contract.md`, `AcmeReport.md`). Dat kan te veel verbergen (een naam als `Ari`
verbergt ook `variables.go`); in de inhoud telt alleen een heel woord.

## Wat gitleaks laat vallen

Gitleaks 8.30.1 leest altijd `.gitleaksignore` in de repo-root, ook als `--gitleaks-ignore-path`
elders naar wijst. Staat daarin een regel voor een regel-id uit `.sensitive-refs.toml`, dan
weigert lighthouse te scannen (COULD NOT CHECK, met regelnummer en regel-id): zo'n regel zou een
treffer stil laten verdwijnen. Regels voor andere regel-id's (de secret-scan) mogen blijven. De
`.gitleaksignore` van de werkmap telt niet: lighthouse wijst `--gitleaks-ignore-path` naar een lege map.

Een commentaar `gitleaks:allow` op de regel zelf laat de treffer wel vallen; dat blijft zo, en is
in de diff zichtbaar.

## Bereik en bekende kost

Alleen getrackte bestanden (`git ls-files`) tellen. Gitleaks (`gitleaks dir`) scant echter de
hele repo-root, ook ongetrackte bomen zoals worktrees onder `.claude/worktrees`; lighthouse
filtert de treffers daarna tegen de getrackte set. Een root met veel ongetrackte bestanden maakt
de scan dus trager zonder dat die bestanden ooit in de uitvoer komen.

Een getrackt bestand dat in de werkmap ontbreekt, of een submodule, slaat de namencheck over.

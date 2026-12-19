---
type: changed
---
De CLI heeft nu één conventie voor agenten, met een gegenereerde inventaris in `docs/cli-inventory.md` die een test bewaakt: elk commando heeft een `--json` of een reden waarom niet, een voorbeeld, een `Exit:`-regel en een stdin-annotatie. Een commando dat een payload op stdin verwacht stopt met exit 2 en `expects a payload on stdin, not a terminal` als stdin een terminal is, in plaats van te wachten op typen. Vragen lopen via één prompt-pakket: `labels migrate` schrijft na een "nee" of EOF nu een regel-einde, en `config --json` escapet geen HTML meer (zelfde waarde). `init --upgrade` meldt bestaande bestanden per soort (`direction: 3 documents present`, `dependabot: <pad> present`) in plaats van `exists; left as it is` per bestand.

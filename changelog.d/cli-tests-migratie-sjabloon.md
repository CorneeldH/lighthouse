---
type: internal
---
De tests van `internal/cli` migreren de database één keer per testproces en kopiëren dat sjabloon naar elke nieuwe database (`store.FreshFromTemplate`); onder `-race` daalt het package lokaal van 202 s naar 42 s, ver onder de testtimeout van 10 minuten.

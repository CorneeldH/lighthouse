---
type: changed
---
De map `docs/developer/planning/` is verwijderd, en `lighthouse architecture check` meldt voortaan elk bestand dat er nog onder staat. Na `lighthouse init --upgrade` (die `paths.specs` en `paths.plans` zet) lezen de commando's de oude standaardmap `docs/developer/planning/{specs,plans}` niet meer mee: verplaats daar vastgelegde specs en plannen naar de map van `paths.*`, of laat `paths.*` ongezet.

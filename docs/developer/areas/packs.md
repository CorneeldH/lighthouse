# Area: packs

*Kolom: taste*

## Crux

Poorten per taal die bewezen vangen, zonder ze te versoepelen. Een taalpakket installeert in elke
repo linters, typecheckers en selectors voor de test-gate, en een onbemande run vertrouwt erop dat
die poorten vangen wat ze beloven. Een regel die stil uit een config valt, een linter die niet echt
is aangesloten of een import die alleen meelift, maakt een poort tot schijn. De poort wordt
betrouwbaar door bewijs, niet door hem soepeler te zetten tot hij groen is.

## Leidend beleid

- Elke blokkerende regel van een pack-hook heeft een canary; een regel zonder canary of een canary
  zonder regel laat de test falen
  ([canary per regel](https://github.com/CorneeldH/lighthouse/pull/444),
  [Kwaliteitspoorten](https://github.com/CorneeldH/lighthouse/milestone/13)).
- Een poort zonder gereedschap, omgeving of passende versie geeft `COULD NOT CHECK`, nooit groen
  ([directe imports](https://github.com/CorneeldH/lighthouse/issues/383)).
- Per taal het gereedschap dat de taal kent, gepind en met getoetste licentie; geen eigen parser
  ([directe imports](https://github.com/CorneeldH/lighthouse/issues/383),
  [Kwaliteitspoorten](https://github.com/CorneeldH/lighthouse/milestone/13)).
- Een poort blokkeert op wat de beurt of de commit raakte, zodat oude schuld een repo niet stilzet
  ([directe imports](https://github.com/CorneeldH/lighthouse/issues/383),
  [gate na commit](https://github.com/CorneeldH/lighthouse/pull/122)).

## Bewust niet

- **N1** Lint- of typeconfiguratie versoepelen om een poort groen te krijgen, ook niet in lighthouse
  zelf ([Kwaliteitspoorten](https://github.com/CorneeldH/lighthouse/milestone/13),
  [pack/go](https://github.com/CorneeldH/lighthouse/pull/60)).
- **N2** Bevindingen in een gebruikersrepo wegwerken; dat is toepassingswerk in die repo
  ([Kwaliteitspoorten](https://github.com/CorneeldH/lighthouse/milestone/13),
  [directe imports](https://github.com/CorneeldH/lighthouse/issues/383)).
- **N3** Nieuwe Python buiten `pack/python`; de bash-hooks van de taalpakketten blijven bash rond hun
  linter ([zonder Python](https://github.com/CorneeldH/lighthouse/pull/286)).
  Uitzondering: `pack/demo-video` heeft eigen Python (de motor van de demo-videoskill). Het pack is
  vrijwillig: alleen wie het aanzet heeft `uv` nodig, en de hooks en poorten blijven zonder nieuwe
  Python.
- **N4** De taalneutrale testskill en de hooks van `pack/core` → core; een pack zet daar geen
  taalspecifieke inhoud in
  ([testskill](https://github.com/CorneeldH/lighthouse/pull/43),
  [pack/go](https://github.com/CorneeldH/lighthouse/pull/60)).

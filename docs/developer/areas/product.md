# Area: product

*Kolom: intent*

## Crux

Iemand die niet Corneel is, installeert lighthouse zonder hulp en landt een PR. De handmatige keten
werkt al zonder controller, maar alleen op de opzet waar hij gebouwd is. Een ander moet hem kunnen
downloaden, met een agent kunnen installeren en via de keten één echt issue tot een PR kunnen
brengen, zonder Go, zonder Corneels paden en zonder dat Corneel meekijkt.

## Leidend beleid

- Installeren gaat via een agent met één handleiding: de agent doet zelf wat kan en vraagt de rest,
  elke keuze met een aanbevolen antwoord
  ([installatiehandleiding voor agents](https://github.com/CorneeldH/lighthouse/issues/88),
  [Product](https://github.com/CorneeldH/lighthouse/milestone/6)).
- Releases gaan automatisch, met binaries per platform en checksums; een release komt alleen van een
  commit waarop de macOS-tests groen waren
  ([releasebeleid](https://github.com/CorneeldH/lighthouse/pull/125),
  [macOS-releasepoort](https://github.com/CorneeldH/lighthouse/pull/339)).
- De download is eenvoudig: een statische site zonder buildstap en zonder script dat je laat draaien
  ([website-download](https://github.com/CorneeldH/lighthouse/pull/153)).
- Een andere opzet telt pas als iemand anders er een echt issue mee tot een PR brengt; wat die
  terugmeldt, wordt een issue hier
  ([M3](https://github.com/CorneeldH/lighthouse/pull/261),
  [Product](https://github.com/CorneeldH/lighthouse/milestone/6)).

## Bewust niet

- **N1** Een installer die Claude Code of plugins zonder akkoord installeert; de agent vraagt eerst
  ([Product](https://github.com/CorneeldH/lighthouse/milestone/6),
  [installatiehandleiding voor agents](https://github.com/CorneeldH/lighthouse/issues/88)).
- **N2** Ondertekenen of notariseren, Homebrew en Scoop
  ([releasebeleid](https://github.com/CorneeldH/lighthouse/pull/125)).
- **N3** Hooks op native Windows; de binary draait er, de hooks vragen WSL
  ([releasebeleid](https://github.com/CorneeldH/lighthouse/pull/125),
  [M3](https://github.com/CorneeldH/lighthouse/milestone/4)).
- **N4** Controller, `serve` of SPA voor een nieuwe gebruiker → dispatcher; de eerste versie is de
  handmatige keten ([Product](https://github.com/CorneeldH/lighthouse/milestone/6),
  [website-download](https://github.com/CorneeldH/lighthouse/pull/153)).
- **N5** Docs voor wie aan lighthouse werkt → meta ([labels](../labels.md)).

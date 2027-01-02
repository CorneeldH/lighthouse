# Strategie

De kern van lighthouse als product, naar Rumelt: diagnose, leidend beleid, en wat bewust niet. De
samenhangende acties zijn de milestones. Dit document legt richting vast, geen status. Citeer een
punt als `strategie/S2`; de uitgangspunten staan in [uitgangspunten.md](uitgangspunten.md), de areas
in [areas/core.md](areas/core.md).

## Diagnose

Agents schrijven de code. Wat een engineer met agents begrenst, is niet de code maar:

- **intent**: weten wat je wilt en dat helder maken;
- **taste**: weten hoe het werk moet gebeuren;
- **context**: de juiste informatie op het juiste moment;
- **aandacht**: hoofdpunten eerst, inzoomen waar nodig;
- **telemetrie**: meten hoe modellen en harnesses worden ingezet, om dat te optimaliseren.

Lighthouse maakt die expliciet en zet ze in de keten. Wie taste kan uitleggen en in de keten
vastlegt, kan op het proces vertrouwen.

## Voor wie

In deze volgorde:

1. Corneel.
2. Een bevriende ontwikkelaar.
3. Collega's bij CEDA.
4. Iedereen.

## Leidend beleid

- *Kolom: taste* Vertrouwen bouwen op gemeten, deterministisch bewijs, zodat de keten doorloopt tot de merge
  ([tick merget](https://github.com/CorneeldH/lighthouse/issues/294),
  [canary per regel](https://github.com/CorneeldH/lighthouse/pull/444)).
- *Kolom: context* De mens houdt instructies, configuratie en promotie
  ([pins](https://github.com/CorneeldH/lighthouse/issues/325),
  [zelflerende lighthouse](https://github.com/CorneeldH/lighthouse/pull/392)).
- *Kolom: taste* Het issue op de forge is de gedeelde staat: board, labels en comments, niet een eigen administratie
  ([statusmodel](https://github.com/CorneeldH/lighthouse/pull/441),
  [handoffs](https://github.com/CorneeldH/lighthouse/pull/242)).
- *Kolom: intent* Lighthouse levert het vermogen, elke repo past het toe
  ([zelflerende lighthouse](https://github.com/CorneeldH/lighthouse/pull/392),
  [gepland op de kaart](https://github.com/CorneeldH/lighthouse/issues/476)).

## Bewust niet

- **S1** *Kolom: intent* Productmonitoring: gebruik, tevredenheid en product-SLO's blijven bij het ontwikkelde
  product; lighthouse meet zijn eigen leverproces. Productiviteit per persoon toont lighthouse alleen
  aan de developer zelf, als eigen tracking en tips; lighthouse enterprise toont een organisatie
  team, repo of organisatie, nooit een persoon
  ([M1](https://github.com/CorneeldH/lighthouse/milestone/2),
  [zelflerende lighthouse](https://github.com/CorneeldH/lighthouse/pull/392),
  [JetBrains DevEco 2026](research/2026-12-20-jetbrains-deveco-lessen.md)).
- **S2** *Kolom: intent* Hosting op SDP of SRC: SRC is een werkplek waarin een run draait, geen plek waar lighthouse
  zelf draait ([M4](https://github.com/CorneeldH/lighthouse/milestone/5)).
- **S3** *Kolom: taste* Een tweede database naast `lighthouse.db`
  ([romp van serve](https://github.com/CorneeldH/lighthouse/pull/76),
  [M2](https://github.com/CorneeldH/lighthouse/pull/123)).
- **S4** *Kolom: intent* Een tweede harness voor runs; Codex blijft reviewer
  ([M2](https://github.com/CorneeldH/lighthouse/pull/123),
  [Werkplek zonder kenn-forge](https://github.com/CorneeldH/lighthouse/milestone/8)).
- **S5** *Kolom: taste* Een eigen sandbox: podman, systemd en Unix-rechten volstaan
  ([Isolatie](https://github.com/CorneeldH/lighthouse/milestone/15)).
- **S6** *Kolom: context* Automatische promotie van model, skill of configuratie: een wijziging volgt op een menselijk
  besluit ([zelflerende lighthouse](https://github.com/CorneeldH/lighthouse/pull/392),
  [pins](https://github.com/CorneeldH/lighthouse/issues/325)).
- **S7** *Kolom: intent* Een derde forge naast GitHub en GitLab
  ([forge-interface](https://github.com/CorneeldH/lighthouse/pull/346),
  [GitLab-forge](https://github.com/CorneeldH/lighthouse/milestone/9)).
- **S8** *Kolom: intent* De dispatcher op Windows of macOS; de dispatcher draait op Linux
  ([werkplek zonder kenn-forge](https://github.com/CorneeldH/lighthouse/pull/291),
  [hostaannames](../host-assumptions.md)).
- **S9** *Kolom: taste* Werk upstream uit eigen beweging: een defect in een extern gereedschap wordt een issue hier,
  met de upstreamtekst als concept ([AGENTS.md](../../AGENTS.md),
  [Controller](https://github.com/CorneeldH/lighthouse/milestone/18)).

## Bewust open

- **O1** *Kolom: context* Skills die lighthouse nu uitwerkt gaan eruit als telemetrie laat zien dat ze voor nieuwere
  modellen niets meer toevoegen; de mens besluit (S6).

## Roadmap

De roadmap zijn de milestones in hun rangorde op de forge
([milestoneprioriteit](https://github.com/CorneeldH/lighthouse/pull/468)); dit document houdt
er geen lijst van bij.

Het verslag van wat er gebeurd is staat bij [het procesverslag](verslag/README.md).

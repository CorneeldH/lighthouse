# Uitgangspunten

Overtuigingen die een beslissing in lighthouse sneller maken, elk in de vorm "X boven Y". Elk heeft
een tegendeel dat iemand redelijkerwijs zou kiezen, en minstens twee beslissingen als bewijs. Citeer
er een als `uitgangspunt C`; de strategie staat in [strategie.md](strategie.md).

**Voorrang.** Een harde regel (`AGENTS.md`, een hook, een gate) wint altijd van een uitgangspunt. Bij
een conflict tussen uitgangspunten wint de hogere: de volgorde in dit bestand is de voorrang. De
letters liggen vast; een vervallen uitgangspunt houdt zijn letter, met `(vervallen)` in de kop.

A en B zeggen wat lighthouse is, C tot en met H hoe de keten dat waarmaakt. C staat niet in conflict
met A: zonder bewijs geldt A niet. H staat na E en boven F en G: een CLI-commando mag erbij, ook als
dat een onderdeel meer is. F staat boven G: een overzichtslaag mag erbij, ook als dat een onderdeel
meer is.

## A. De mens bepaalt intent en taste, de keten doet de rest op bewijs, boven de mens als ritueel goedkeurder

Vertrouwen geldt per soort wijziging en is intrekbaar.

*Waarom*: een goedkeuring die de uitkomst niet verandert, kost aandacht en levert niets.

*Bewijs*: [#294](https://github.com/CorneeldH/lighthouse/issues/294), [#121](https://github.com/CorneeldH/lighthouse/issues/121), [pins](https://github.com/CorneeldH/lighthouse/issues/325)

## B. Het doel van een praktijk boven zijn menselijke vorm

*Waarom*: lighthouse is AI-native: een praktijk blijft om wat hij bereikt, niet omdat mensen hem zo
deden.

*Bewijs*: [repo zonder Python](https://github.com/CorneeldH/lighthouse/pull/371), [handoffs](https://github.com/CorneeldH/lighthouse/pull/242), [gate na commit](https://github.com/CorneeldH/lighthouse/pull/122)

## C. Luid "kon niet controleren" boven stil groen

Ook in metingen: een eerlijk label boven een mooie metriek.

*Waarom*: een gate die stil stopt met kijken, ziet eruit als schone code.

*Bewijs*: [zonder Python](https://github.com/CorneeldH/lighthouse/pull/286), [canary per regel](https://github.com/CorneeldH/lighthouse/pull/444), [kaarten](https://github.com/CorneeldH/lighthouse/pull/107)

## D. Een check boven een oordeel of een herinnering

Wat te controleren is, wordt een check, en een fout wordt er een.

*Waarom*: een check geeft op elke machine hetzelfde oordeel; een herinnering niet.

*Bewijs*: [releasebeleid](https://github.com/CorneeldH/lighthouse/pull/125), [leesgrens triage](https://github.com/CorneeldH/lighthouse/pull/201), [beoordelingstabel](https://github.com/CorneeldH/lighthouse/issues/390)

## E. Eén bron boven een kopie die kan afdrijven

*Waarom*: twee bronnen lopen stil uit elkaar.

*Bewijs*: [forge via REST](https://github.com/CorneeldH/lighthouse/pull/421), [werkplek zonder kenn-forge](https://github.com/CorneeldH/lighthouse/pull/291), [milestoneprioriteit](https://github.com/CorneeldH/lighthouse/pull/468)

## H. Elke handeling als CLI-commando boven een handeling die alleen de UI kent

De UI van `lighthouse serve` draait op de API; API en CLI delen één Go-functie per handeling.

*Waarom*: een agent bedient lighthouse via de terminal; wat alleen in de UI kan, bestaat voor hem niet.

*Bewijs*: [CLI eerst](https://github.com/CorneeldH/lighthouse/pull/772), [#579](https://github.com/CorneeldH/lighthouse/issues/579)

## F. Overzicht eerst, inzoomen waar nodig, boven alles tegelijk

*Waarom*: aandacht is schaars.

*Bewijs*: [systeemkaart](https://github.com/CorneeldH/lighthouse/pull/157), [plattegrond na init](https://github.com/CorneeldH/lighthouse/pull/188), [prioritering](https://github.com/CorneeldH/lighthouse/pull/405)

## G. Weinig onderdelen die bewezen iets toevoegen boven meer machinerie

Dit geldt voor *wat* we bouwen, niet voor hoe grondig een gate controleert.

*Waarom*: elk onderdeel kost context, tokens en uitleg.

*Bewijs*: [spec-adversary opgeheven](https://github.com/CorneeldH/lighthouse/issues/143), [repo zonder Python](https://github.com/CorneeldH/lighthouse/pull/371), [website-download](https://github.com/CorneeldH/lighthouse/pull/153)

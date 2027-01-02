---
type: changed
---
Releases gaan elke week vanzelf: de releasetrein knipt in de eerste run van een ISO-week met releasebare fragmenten een branch `release/v0.JJWW` en brengt die na de soak uit als `v0.JJWW.PATCH` (bijvoorbeeld `v0.2701.0` in week 1 van 2027). `Release: ja` in een milestone-beschrijving en het sluiten van een milestone starten de trein niet meer; een oudere, nog niet uitgebrachte releasebranch vervalt zodra een nieuwere week is uitgebracht. De hand-dispatch `action: split` blijft.

# Inbox-acties: antwoorden en gedaan melden

Vanuit de Inbox van `lighthouse serve` kun je een 🤖 Vraag beantwoorden en een item als gedaan
melden (#871). De UI en de CLI (`lighthouse state answer`, `lighthouse state done`) roepen dezelfde
functies aan in `internal/inboxact`; de routes zijn `POST /api/inbox/answer` en
`POST /api/inbox/done`. Zie ook de [architectuur van server](architecture/server.md), *Writing*, en
de richting in [server/N3](developer/areas/server.md).

## Live toetsing vóór het schrijven

`inboxact` leest het issue en de comments opnieuw van de forge (`issuestate.Read`, met het
vertrouwensfilter van `answer_permissions`) voordat het iets schrijft. Een verouderde Inbox kan dus
geen Vraag beantwoorden die weg is of al een antwoord heeft. Van de 🚀-reacties telt alleen die van
de login van het token. Een antwoord is de tekst van `protocol.RenderAnswer`: per deelvraag een
regel `<n>. <vraag> → <optie>`, en bij één deelvraag alleen de tekst van de optie, de vorm die de
tick leest op een handen-Vraag (`gedaan`, `geef terug`). `Done` haalt `needs_action` weg met
`issuestate.ClearAction`.

## Weigeringen

Een weigering heeft een Nederlandse reden: 422 op de routes, afsluitcode 1 op de CLI. Andere eisen:
de routes vragen JSON (415 anders) en weigeren een vreemde origin (403); na succes wordt de cache van
de repo bijgewerkt, niet opnieuw opgebouwd.

- Een Vraag naar één punt (`workflow-merge`, `decisions-change`, `ci-rerun`) wordt geweigerd met een
  verwijzing naar de forge en #417, tot vaststaat hoe de dispatcher een UI-antwoord behandelt.
- Een antwoord dat rechten geeft (een pusher-sha) vraagt een tweede klik (`Confirm`).

## Rolcheck

`Role` controleert of de login van het token mag antwoorden: eenmaal bij de start van `serve`
(asynchroon, zichtbaar als optioneel `answer_role` in de Inbox) en opnieuw bij elke schrijfactie. De
tailnet blijft de toegangsgrens (`server/N2`).

## Bekende beperkingen

- Twee tabbladen die tegelijk antwoorden kunnen allebei posten: de forge heeft geen lock.
- `answer_role` na een mislukte startcheck blijft staan tot een herstart.
- Een Vraag naar één punt is niet te beantwoorden vanuit de UI.
- Een eindtoets van het hervatten door de tick bestaat niet; die kant is gedekt door `IsAnswer` en de
  rolcheck.

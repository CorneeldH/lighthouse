# Spec en plan als werkbestand, levende docs bijgewerkt in de PR (#622)

Issue: [#622](https://github.com/CorneeldH/lighthouse/issues/622). Milestone 24, *Levende docs:
kennis uit specs en reviews blijft bij de code*, deel 1.

Deze spec is de laatste die onder `docs/developer/planning/` wordt gecommit.

## Waarom

In `docs/developer/planning/` staan 102 specs en 214 plannen. Ze beschrijven hoe iets ooit
gebouwd is, niet hoe het nu werkt. Wie het systeem wil begrijpen, mens of agent, moet ze naast de
code leggen en zelf uitzoeken wat nog klopt. Sinds #726 (PR #748) heeft elke area een levend
architectuurdoc in `docs/architecture/<area>.md`, met packages, hoofdstromen, invarianten en
afgewezen aanpakken. Daar hoort de kennis uit spec en plan te landen, in dezelfde PR als de code.

Spec en plan blijven nuttig als werkbestand: om over te denken, te reviewen en uit te voeren. Na de
merge zijn ze een momentopname. Die momentopname bewaart het issue, als comment.

## Besluiten over de ontwerpvragen

1. **Het werkbestand is de bron.** `lighthouse post-artefact` zet het na elke reviewronde als
   nieuwe versie in het issue. Het issue is het archief, het bestand de werkplek. Afgewezen: het
   issue-comment als bron (vraagt een ophaalstap vóór elke bewerking; een lokale bewerking zonder
   post gaat stil verloren) en beide met de hand bijhouden (drijft af, uitgangspunt E).
2. **De koppeling blijft issuenummer plus soort plus poging.** Nieuwe reviewrecords dragen al een
   `trajectory`-veld (`{repo, issue}`). Het werkbestand houdt de huidige naamvorm
   `<datum>-issue-<n>-<slug>[-design].md`, zodat `LedgerIssue` en de afleiding voor oude records
   blijven werken. Afgewezen: de id van het issue-comment (bestaat pas na het posten) en een hash
   van de inhoud (verandert bij elke bewerking).
3. **`write-pr` toetst de docs per geraakte area.** Een nieuw subcommando
   `lighthouse architecture affected` leidt uit de diff de geraakte areas af, via de bestaande
   toewijzingen in de front matter van het area-doc (`packages:`, `skills:`, `paths:`). Elke geraakte area heeft zijn doc in
   de diff, of een reden waarom dat niet hoeft. Afgewezen: "de diff raakt iets onder `docs/`" (een
   changelog-fragment haalt dat al) en alleen het oordeel van de agent (uitgangspunt D).
4. **De eenmalige verwerking gaat naar aparte issues.** #622 doet de regel, het gereedschap en de
   bewijslinks van de richtingsdocs. Acht area-issues verwerken de specs en plannen per area. Een
   slot-issue verwijdert `docs/developer/planning/` en weigert daarna nieuwe bestanden daar.
   Afgewezen: alles in deze PR (300+ bestanden waar niemand de kennisoverdracht reviewt) en de map
   verwijderen zonder verwerking (dan gaan vooral de afgewezen aanpakken verloren).

Ook besloten in het gesprek:

- **Geen check bij het opruimen van een worktree.** Het vangnet is posten na elke reviewronde, plus
  `write-pr` dat de laatste versie post.
- **Skills blijven onder area `core`.** Een area is een verantwoordelijkheid, geen bestandssoort.
  Een keten-skill hoort bij zijn gate (`write-pr` bij `pr-create-gate` en `internal/evidence`).
  Wordt `docs/architecture/core.md` te lang, dan is splitsen een eigen issue, langs de lijn van de
  verantwoordelijkheid.
- **De weigering van nieuwe bestanden onder `docs/developer/planning/` wacht op het slot-issue.**
  Zolang de map bestaat, weigert niets er een commit in. Nieuwe specs en plannen komen er vanzelf
  niet meer, omdat `init --upgrade` `paths.*` naar `.lighthouse/work/` zet.

## Doelen

- Een spec of plan dat na deze PR ontstaat, staat in `.lighthouse/work/{specs,plans}/` van de
  worktree (gitignored) en als versieketen van comments in het issue. Het komt in geen commit.
- `review-spec`, `review-plan`, `write-handoff`, `start-issue`, de pusher, telemetry en de KPI
  `paths` werken op dat werkbestand.
- Een plan heeft een taak "docs bijwerken".
- `write-pr` zet een `Docs`-rij in de Evidence-tabel, gestaafd door
  `lighthouse architecture affected`, en werkt een ontbrekend area-doc zelf bij.
- `close-issue` controleert die rij en wijzigt zelf geen docs.
- De bewijslinks in `docs/developer/strategie.md`, `docs/developer/uitgangspunten.md` en
  `docs/developer/areas/*.md` wijzen naar een issue, PR of milestone. `lighthouse direction check`
  blijft groen.
- `AGENTS.md` beschrijft de nieuwe regel.
- De negen vervolgissues staan op de milestone, met hun blokkades.

## Niet-doelen

- De verwerking van de bestaande specs en plannen zelf. Dat doen de acht area-issues.
- Het verwijderen van `docs/developer/planning/` en een check die nieuwe bestanden daar weigert.
  Dat doet het slot-issue.
- Een nieuwe area, of het splitsen van `core`.
- Een check bij `git worktree remove`.
- Het *Contract* per onderdeel (#499). Kiest die verkenning voor een Contract, dan gaat de kennis
  daarheen; dit ontwerp legt niets vast dat dat in de weg zit.

## Anti-doelen

- **Een spec die alleen nog in een gitignored bestand staat.** Als de worktree weg is en het issue
  niets heeft, is het werk kwijt. Elke reviewronde en `write-pr` posten daarom.
- **Een docs-check die stil groen is.** Een PR die alleen `pack/core/skills/…` wijzigt, moet een
  area raken. Daarom telt `affected` `skills:` en `paths:` mee naast `packages:`.
- **Een tweede opslag** naast het issue en `lighthouse.db` (No-Go van de milestone).
- **Gebroken richtingsdocs in de tussentijd.** `direction check` blijft groen tijdens elke stap,
  ook als de map later weggaat.

## Aanpakken

Overwogen voor de plek van het werkbestand:

- **A. `.lighthouse/work/{specs,plans}/` in de worktree, gitignored** (gekozen). Ligt naast de
  code waar de sessie draait, overleeft een sessiewissel in dezelfde worktree, en de controller
  geeft het pad door zoals nu. Alleen `.lighthouse/work/` wordt genegeerd; de rest van
  `.lighthouse/` blijft gevolgd.
- **B. In de datadir van lighthouse, buiten de repo.** Overleeft het opruimen van een worktree,
  maar de devcontainer van een controller-run mount de datadir grotendeels read-only, en een pad
  buiten de repo breekt de bestaande pad-logica (`gitpath`, de pusher).
- **C. Geen bestand, alleen het issue-comment.** Zie besluit 1.

Overwogen voor de docs-check: zie besluit 3.

## Ontwerp

### Werkbestanden

- De defaults van `paths.specs` en `paths.plans` in de binary blijven
  `docs/developer/planning/{specs,plans}`. Een repo stapt over doordat `lighthouse init --upgrade`
  in één keer drie dingen schrijft: de regel `.lighthouse/work/` in `.gitignore`, de expliciete
  waarden `paths.specs = ".lighthouse/work/specs"` en `paths.plans = ".lighthouse/work/plans"` in
  `lighthouse.toml`, en de nieuwe skills. Een repo die niet geüpgraded is, houdt zo het oude
  gedrag volledig, ook met een nieuwere binary. Een repo die `paths.*` al zelf zet, houdt zijn
  waarde; `init` overschrijft die niet. *(eigen keuze na spec-review, r1-f6)*
- Lighthouse zelf krijgt die drie wijzigingen via de dogfood-upgrade in deze PR.
- *Aan de bouwer:* hoe `init` nu een `.gitignore`-regel beheert (`internal/initcmd/gitignore.go`)
  en hoe het een sleutel in `lighthouse.toml` zet zonder de rest te raken.
- **Werkbestand of gevolgd bestand beslist `git check-ignore`, niet de map.** Is het pad
  genegeerd, dan is het een werkbestand: geen commit-eis, geen push, sums uit de bytes. Is het
  gevolgd (de oude map, of een repo met een eigen gevolgde `paths.specs`), dan blijft het oude
  gedrag, skills inbegrepen. *(eigen keuze na spec-review, r1-f7)*
- Een gecommit bestand onder de oude defaults blijft leesbaar zolang het er staat: lezers in de
  worktree die een spec of plan zoeken (telemetry `findWrittenPlan`, `pr-open-points`) zoeken
  eerst onder `paths.*` en vallen terug op de oude map `docs/developer/planning/{specs,plans}` als
  die bestaat. De pusher leest anders, zie *Pusher*. Die terugval gaat weg met het slot-issue.

### `lighthouse post-artefact` zonder commit

Nu eist `post-artefact` een gecommit, schoon bestand en pusht het zo nodig (stap 2 en 3 in
`internal/postartefact`). Het metadata-veld `commit` is verplicht in `internal/protocol`, en de
kopregel van het comment linkt naar het bestand op die commit.

Nieuw:

- Stap 2 en 3 vervallen voor een werkbestand (genegeerd volgens `git check-ignore`): geen
  commit-eis, geen push.
- `commit` wordt optioneel in de metadata. Zonder `commit` heeft de kopregel geen bloblink en noemt
  hij de bestandsnaam. Oude comments met `commit` blijven geldig.
- Stap 5 vergelijkt alleen nog de hash; de controle `commitKnown` vervalt, voor elke versie.
  *(eigen keuze na spec-review, r1-f13)*
- Een binary van vóór deze wijziging parseert een comment zonder `commit` niet, telt die versie
  dus niet mee, en post bij een eigen post een tweede "versie N". De minimale versie die ketens met
  werkbestanden leest, is de release van deze PR; het changelog-fragment zegt dat, en de
  controller-host en nodes moeten die versie draaien. *(eigen keuze na spec-review, r1-f6)*
- Nieuw subcommando `lighthouse post-artefact fetch <nr> --kind spec|plan [--file <naam>]`: zet
  de nieuwste complete versie van één keten terug als werkbestand onder `paths.*`, met de
  bestandsnaam uit de metadata (`file`). Een keten is soort plus bestand. Heeft het issue meer dan
  één keten van die soort, dan is `--file` verplicht; zonder is het exit 1 met de namen. Een
  bestaand bestand met een andere hash wordt niet overschreven: exit 1 met een `artefact:`-regel.
  Dit is het herstelpad voor een nieuwe worktree. *(eigen keuze na spec-review, r1-f4)*
- **Alleen vertrouwde auteurs tellen.** Elke lezer van een keten (`fetch`, de dispatcher, de
  pusher) telt alleen comments waarvan de auteur door `dispatch.Trust` komt
  (`[dispatch] answer_permissions`), hetzelfde mechanisme als voor antwoorden. Een versie van een
  onvertrouwde auteur wordt overgeslagen en in de uitvoer genoemd. De repo is publiek: zonder dat
  filter kan iedereen een "versie 99" van een plan posten. *(eigen keuze na spec-review, r1-f2)*

*Aan de bouwer:* de exacte vorm van het subcommando (`fetch` als subcommando of `--fetch` als
vlag), zolang het één commando blijft.

### Overgang: oude en nieuwe map naast elkaar

Issues die al lopen, hebben een gecommitte spec of plan onder `docs/developer/planning/`. Tot het
slot-issue accepteren de schrijvers (`post-artefact` en `plan-review-record`, voor beide soorten)
beide mappen. Voor een gevolgd bestand blijft het oude gedrag: commit-eis, push, `commit` in de
metadata, sums via `git show`. Voor een werkbestand geldt het nieuwe gedrag. De soort (spec of
plan) volgt uit de map, in beide gevallen. *Mijn keuze.*

### Reviewrecords zonder commit

Nu verankert een reviewrecord het document aan een commit: `review.Start`
(`internal/review/record.go`) eist een gecommit document en zet `reviewed_sha` op `HEAD`;
`setDocSums` hasht via `git show <sha>:<pad>`; `planFile` in `internal/review/index.go` leest het
plan op `final_sha` of op `origin/<default>`.

Nieuw, voor een werkbestand:

- `reviewed_sha` en `final_sha` blijven de `HEAD` van de branch: de stand van de code tijdens de
  review. Ze verankeren het document niet meer.
- `start` slaat de sum en de artefacthash van de bytes die ronde 1 reviewt op in `attempt.json`.
  Daar komt `<kind>_sha256_reviewed` vandaan. `write` neemt `_sha256_final` (en `specs[].sha256`)
  uit het werkbestand op dat moment. Zo blijft zichtbaar dat de tekst tussen ronde 1 en het einde
  veranderde. *(eigen keuze na spec-review, r1-f8)*
- Elke ronde legt de artefacthash vast van de versie die ze las (de snapshot
  `round-<n>.snapshot.md`, gehasht zoals `post-artefact` hasht: de eerste 12 hextekens van de
  sha256). Daarmee is elke ronde te koppelen aan een versie in het issue. *(eigen keuze na
  spec-review, r1-f8)*
- Bij `write` kopieert het record het werkbestand naar de recordmap in de datadir
  (`<kind>.md`, naast `record.json`). `planFile` leest het plan daar als het niet in git staat. Zo
  blijven `plan_tasks` en de plangrootte meetbaar nadat de worktree weg is. De recordmap is de
  bestaande opslag van reviewrecords, die al snapshots per ronde bewaart; dit is geen tweede
  artefactopslag in de zin van de No-Go. *(eigen keuze na spec-review, r1-f15)*

Voor een gevolgd document (`git check-ignore` zegt nee) blijft alles bij het oude: `start` eist
een commit, en de skills committen eerst. `review-spec` en `review-plan` zeggen "commit eerst"
alleen nog voor een gevolgd document. *Mijn keuze*, als goedkoopste manier om de koppeling van
besluit 2 te houden zonder commit. *(r2-f1)*

### Pusher: spec en plan uit het issue

`intentDocs` (`internal/pusher/pusher.go`) leest spec en plan nu uit de branch-commit, in de eigen
kale clone van de pusher. De worktree van een run is onbetrouwbare invoer, en de pusher leest daar
nooit een bestand. Nieuw: de pusher haalt van elke spec- en planketen van het issue de nieuwste
complete versie, via de forge, en behandelt die als data. Alleen comments van een vertrouwde
auteur tellen (zie `post-artefact`, *Alleen vertrouwde auteurs tellen*): de run en de gebruiker
posten met een vertrouwde rol, een willekeurige bezoeker van de publieke repo niet. Een bestand
onder de oude map in de branch-commit blijft tijdens de overgang een bron. Geen keten en geen
bestand: de intent-review draait zonder spec en plan, en zegt dat in zijn uitvoer. *Besluit van de
gebruiker*, met het vertrouwensfilter en alle ketens als eigen keuze na de spec-review (r1-f2,
r1-f4).

### Controller: werkbestand terug vóór de start

`dispatch.Relocate` (`internal/dispatch/relocate.go`) zet een handoff-pad van buiten de worktree
om naar het bestand met dezelfde staart in de worktree van de run, en geeft een fout als dat er
niet is. Een pad dat al onder de worktree ligt, laat het ongecontroleerd door. Alleen de lokale
werkplek hergebruikt dezelfde worktree; kenn-forge of een andere node krijgt een verse worktree
zonder het gitignored bestand. Op een node draait `Relocate` op de node zelf, via de
relocate-route van `internal/nodeserve`.

Nieuw: valt het handoff-pad onder `paths.specs` of `paths.plans`, dan zorgt de start ervoor dat
dat bestand in de worktree staat, ook als het pad al onder de worktree ligt *(r1-f12)*:

- De dispatcher haalt de keten met de bestandsnaam van het handoff-pad uit het issue (`--file`, met
  het vertrouwensfilter), dus precies het plan van de handoff, niet de nieuwste van zijn soort.
  *(r1-f4)*
- Lokaal schrijft de dispatcher het bestand in de worktree als het ontbreekt, en roept dan
  `Relocate` aan.
- Op een node gaat de inhoud mee in het relocate-verzoek: `internal/nodeapi` krijgt een optioneel
  veld met bestandsnaam en inhoud, en de node schrijft het in zijn worktree als het ontbreekt,
  vóór zijn eigen `Relocate`. De node heeft zo geen forge-toegang nodig. Mee te veranderen:
  `internal/nodeapi`, `internal/nodeserve`, en de kenn-forge-adapter in
  `internal/workplace/kennforge`. *(eigen keuze na spec-review, r1-f3)*
- Geen vertrouwde keten in het issue: `start_failed` met die reden, zoals nu bij een ontbrekend
  pad.

*Besluit van de gebruiker*, uitgewerkt na de spec-review.

### Skills

Alle wijzigingen in `pack/core/skills/`; daarna `init --upgrade` en de geïnstalleerde kopieën
committen (regel *Dogfood*).

Elke skill die een spec of plan commit of verwacht dat het gecommit is, vertakt op
`git check-ignore -q <document>`. Genegeerd: het werkbestandpad hieronder. Gevolgd: het huidige
gedrag, met commit, ongewijzigd. Dat geldt voor `review-spec`, `review-plan` en
`write-handoff`. *(r2-f1)*

- **`review-spec`, `review-plan`:** reviewen het document. Na elke ronde
  `lighthouse post-artefact <nr> <document>`, ook in een controller-run. Een werkbestand wordt
  niet gecommit; een gevolgd document wel, zoals nu ("commit eerst", "commit de fixes eerst").
  De reviewrecords dragen `trajectory` zoals nu.
- **`start-issue`:** geeft `lighthouse config paths.specs`/`paths.plans` door zoals nu (de waarde
  verandert). Nieuw: heeft het issue een spec- of plancomment en de worktree geen werkbestand, dan
  haalt stap 3 het op met `post-artefact fetch`.
- **`write-handoff`:** het anker blijft het pad van het document. Voor een werkbestand werkt de
  post van stap 3 zonder commit en pusht niets; voor een gevolgd document blijft het zoals nu.
- **`superpowers:writing-plans` (aanwijzing via `start-issue` en `AGENTS.md`):** elk plan heeft
  een taak "Docs bijwerken": per area die het plan raakt, wat er in `docs/architecture/<area>.md`
  verandert, of waarom niets.
- **`write-pr`:** zie *Docs-rij*. Post vóór de PR de laatste versie van spec en plan met
  `post-artefact` (idempotent).
- **`close-issue`:** controleert de `Docs`-rij, zie *Docs-rij*. Wijzigt zelf geen docs; een rij die
  niet klopt, is een open criterium.

### `lighthouse architecture affected`

- Leest de front matter van alle area-docs onder `[paths] architecture`, met de bestaande parser
  (`internal/architecture/doc.go`). De front matter kent al drie toewijzingen: `packages:`
  (Go-packages, `/...` voor een boom), `skills:` (skillmappen, zoals
  `pack/core/skills/write-pr`) en `paths:` (lijst van `{path, summary}`, prefix-semantiek). Er
  komt geen nieuw veld bij: de skills van `core` staan al in `skills:`, `pack/core/hooks/` en
  andere mappen in `paths:`, en de taalpakketten onder `packs`. *(eigen keuze na spec-review,
  r1-f1)*
- Bepaalt de gewijzigde bestanden: standaard de diff van `HEAD` tegen de merge-base met
  `origin/<default branch>`; met `--commit <sha>` de bestanden van die ene commit (voor een
  squash-commit na de merge).
- Wijst elk bestand toe aan een area via `packages:`, `skills:` of `paths:`, zoals
  `architecture check` dat al doet. Bestanden zonder area tellen niet mee.
- **Een `paths:`-entry kan buiten de check vallen**, met de nieuwe optionele sleutel
  `affects: false` naast `path` en `summary`. Zo'n entry blijft van zijn area, maar een gewijzigd
  bestand eronder maakt die area niet `untouched`. In deze PR krijgen die sleutel: in `meta`
  `changelog.d/` (elke PR voegt een fragment toe) en `docs/developer/` (richtingsdocs, geen
  architectuur); in `packs` `tests/pack/` (fixtures die ook core-wijzigingen raken). Zonder die
  uitzondering raakt elke PR `meta`, en wordt de rij ruis. Een test bewaakt het: een diff met
  alleen een changelog-fragment plus een core-wijziging met `core.md` geeft exit 0.
  *(eigen keuze na spec-review, r1-f5)*
- Uitvoer: één regel per geraakte area, `<area> <pad naar area-doc> touched|untouched`. Exit 0 als
  elke geraakte area `touched` is, 1 als er minstens één `untouched` is, 2 bij COULD NOT CHECK.
- Zonder `[paths] architecture` print het `off` en geeft exit 0, zoals `architecture check`.
  `write-pr` zet dan geen `Docs`-rij. Een repo zonder area-docs merkt niets van deze check.
  *Mijn keuze.*
- Een lege diff (zonder `--commit`: `HEAD` is de merge-base, zoals in een losgekoppelde checkout
  van `origin/<default>`) is exit 2 COULD NOT CHECK, nooit een stille 0. Zo kan de rij na de merge
  niet stil groen worden. *Mijn keuze.*
- *Aan de bouwer:* welke gevolgde bestanden nu onder geen enkele area vallen (bijvoorbeeld
  `tests/`, `e2e/`, `cmd/`, `.claude/`), en of een ervan een `paths:`-entry verdient. Een bestand
  zonder area is geen fout, maar valt buiten de check.

### Docs-rij

`write-pr` voegt in V2 een criterium toe aan elke PR met `Refs #N`, ook als het issue het niet
noemt:

1. Draai `lighthouse architecture affected`.
2. Exit 0: rij `Docs` met als commando `lighthouse architecture affected`.
3. Exit 1: werk per `untouched` area het area-doc bij, in een eigen commit
   (`docs(architecture): …`), en draai opnieuw.
4. Hoort een geraakte area echt geen docs-wijziging te hebben (een pure refactor, een testfix), dan
   sluit `write-pr` die area uit met `--except <area>` (herhaalbaar) en zet de reden in de AC-cel:
   `Docs bijgewerkt (behalve usage: alleen een testfix)` met commando
   `lighthouse architecture affected --except usage`. Met `--except` telt die area niet mee voor
   de exitcode. Zo blijft de rij een commando dat `--before-pr` draait, en staat de reden zichtbaar
   in de PR.
5. Exit 2: de rij wordt `niet meetbaar` met de reden, zoals andere niet-meetbare rijen.

`lighthouse architecture affected` komt op de Evidence-allowlist, in `internal/evidence` en in de
tabel van `write-pr` en `close-issue`: zonder argumenten, met `--commit <sha>` en met
`--except <area>`.

`close-issue` controleert na de merge elke `Docs`-rij tegen de squash-commit van de PR waar die
rij uit komt. Een issue kan meerdere PR's hebben (`Refs`, dan `Closes`), elk met een eigen
`Docs`-rij en eigen uitzonderingen. Daarom voegt `close-issue` zelf, bij het opbouwen van zijn
evidence-bestand, `--commit <squash-sha van die PR>` toe aan elke `Docs`-rij. De `--except`-areas
van de rij blijven staan. Een `Docs`-rij telt als een eigen criterium per PR, niet als één
criterium waar alleen de laatste PR geldt. Exit 1 is een open criterium. De rij in de PR-body
zelf blijft ongewijzigd. *(eigen keuze na spec-review, r1-f9)* `close-issue` beoordeelt ook of de reden
in de AC-cel de uitsluiting draagt; een reden die dat niet doet, is een open criterium.

### Bewijslinks in de richtingsdocs

Alle links naar `docs/developer/planning/` in `docs/developer/strategie.md`,
`docs/developer/uitgangspunten.md` en `docs/developer/areas/*.md` worden eenmalig omgezet. Tel ze
bij de bouw opnieuw; ze groeien nog. *(r1-f10)*

- Een bestandsnaam met `issue-<n>` wordt een link naar issue `<n>`
  (`https://github.com/CorneeldH/lighthouse/issues/<n>`).
- Een bestand zonder issuenummer wordt een link naar de PR die het toevoegde, gevonden met
  `git log --diff-filter=A`: neem de laatste `(#n)` in de subject en controleer via de forge dat
  `n` een PR is. Anders: een link naar het issue `n`, of, zonder nummer, naar de commit.
  *(eigen keuze na spec-review, r1-f14)*
- Een link met een anker (`…design.md#sectie`) verliest het anker; de linktekst blijft.
- Het telt voor de twee-bewijslinkeis van `direction check` (`evidenceLinks`) als bewijslink, net
  als nu. Een URL met `://` slaat `checkLinks` al over.

Een kleine Go-helper of script doet de omzetting, met een test op een paar voorbeelden; het script
zelf hoeft niet in de repo te blijven. *Aan de bouwer:* of `direction check` een link naar
`planning/` vanaf nu een bevinding maakt. Dat is gewenst als het niets anders breekt.

### `AGENTS.md`

De regel *Planning documents* wordt:

> **Planning documents.** Spec en plan zijn werkbestanden in `.lighthouse/work/{specs,plans}/`
> (gitignored) en een versieketen van comments in het issue; ze komen in geen commit. Wat blijft,
> gaat naar `docs/architecture/<area>.md`, in dezelfde PR als de code.

`docs/architecture/meta.md` (area `meta`: docs voor wie aan lighthouse werkt) beschrijft de stroom
werkbestand → issue-comment → area-doc.

### Vervolgissues

Met `/lighthouse-write-issue`, op milestone 24:

- Acht area-issues, één per area (`core`, `dispatcher`, `init`, `meta`, `packs`, `product`,
  `server`, `usage`): lees de specs en plannen van de area, zet wat nog klopt in het area-doc
  (vooral *Invariants* en *Rejected approaches*), laat de rest in de git-geschiedenis.
- Eén slot-issue, geblokkeerd door de acht: verwijder `docs/developer/planning/`, haal de
  terugval op de oude map weg, en laat een check een nieuw bestand onder
  `docs/developer/planning/` weigeren. Dit issue krijgt AC 7 en de tweede helft van AC 1 van #622.

De body van #622 wordt aangepast: AC 7 en "een commit met een bestand onder
`docs/developer/planning/` wordt niet meer gemaakt" verhuizen naar het slot-issue, met een link.

### Wat aan de oude paden hangt

Mee te veranderen, uit de verkenning:

- `internal/initcmd`: de `.gitignore`-regel en de expliciete `paths.*` in `lighthouse.toml`. De
  defaults in `internal/config` en `internal/repoconfig` blijven.
- `internal/postartefact`, `internal/protocol`: zie hierboven.
- `internal/review/openpoints.go`, en `write-pr` dat via `pr-open-points` de docs van de branch
  zoekt: lezen het werkbestand onder `paths.*`, met de terugval op de oude map.
- `internal/telemetry/collect/plan.go` (`findWrittenPlan`): leest eerst de kopie in de recordmap
  (zie *Reviewrecords zonder commit*), dan het geschreven pad, dan de oude plekken. Een run zonder
  reviewrecord, waarvan de worktree weg is, verliest de plantekst in telemetry. Dat is aanvaard:
  collect krijgt geen forge-toegang. *Mijn keuze.*
- `internal/kpi/startissue.go` (KPI `paths`) en `docs/site/data/config.json`: tellen een nieuw
  spec/plan op het nieuwe pad als goed. Een werkbestand is gitignored, dus de KPI kan niet meer op
  commits tellen. *Aan de bouwer:* tel op de `Write`-aanroepen in het transcript, zoals de KPI
  `worktree-first`.
- `internal/cli/tick_versions.go`: de hard gecodeerde `versionSpec` onder `planning/specs` wordt
  een link naar het issue.
- `internal/packcontract/review_test.go`: de verboden literal `developer/planning/` blijft verboden
  in skilltekst.
- Fixtures in `internal/dispatch/testdata/decide/`, `internal/review/*_test.go` en
  `internal/kpi/startissue_test.go`: blijven geldig, want de default in de binary verandert niet; alleen tests van de
  dogfood-`lighthouse.toml` gaan mee.
  Een fixture die een oud gecommit pad als historisch gegeven gebruikt, blijft staan.

## Randvoorwaarden

- Regel *Dogfood*: na een wijziging onder `pack/` de upgrade met verborgen token draaien en de
  geïnstalleerde kopieën committen. CI eist `No changes.`
- Een fragment in `changelog.d/`.
- `lighthouse imports check` en `[test_gate] command` voor elke commit.
- Skills in het Engels, artefacten in het Nederlands.
- `lighthouse direction check` en `lighthouse architecture check` blijven groen na elke commit.
- Controller-runs: het werkbestand ligt in de worktree van het issue, en de dispatcher zet het
  terug in een verse worktree (zie *Controller*). `post-artefact` pusht niets meer voor een
  werkbestand, dus `workflow-push-gate` raakt het niet.
- De pusher leest nooit een bestand in de worktree van een run.

## Open voor het plan

- De volgorde: eerst `post-artefact` zonder commit en `fetch`, dan de defaults, dan de skills.
  Anders staat er een tussenstand waarin `review-spec` een gitignored bestand probeert te posten.
- Of de omzetting van de bewijslinks een eigen commit wordt (voorkeur: ja, los te reviewen).

## Aan de bouwer

- Hoe `init` de regel `.lighthouse/work/` in de `.gitignore` van een andere repo beheert.
- De vorm van `post-artefact fetch`.
- Welke gevolgde bestanden onder geen area vallen, en of een `paths:`-entry nodig is.
- Of `direction check` een link naar `planning/` een bevinding maakt.
- Hoe de KPI `paths` telt zonder commits.

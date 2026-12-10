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
   `lighthouse architecture affected` leidt uit de diff de geraakte areas af, via `packages:` en
   een nieuw veld `paths:` in de front matter van het area-doc. Elke geraakte area heeft zijn doc in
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
  niet meer, omdat de defaults verhuizen.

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
  area raken. Daarom `paths:` naast `packages:`.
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

- `.gitignore` krijgt `.lighthouse/work/`.
- De defaults van `paths.specs` en `paths.plans` worden `.lighthouse/work/specs` en
  `.lighthouse/work/plans`, in `internal/config` en `internal/repoconfig`. Een repo die ze in
  `lighthouse.toml` expliciet zet, houdt zijn waarde. Lighthouse zelf zet ze niet.
- `lighthouse init` schrijft de regel `.lighthouse/work/` in de `.gitignore` van een repo, net als
  andere beheerde regels. Zonder die regel komt een werkbestand bij een `git add -A` toch in een
  commit. *Aan de bouwer:* hoe `init` nu een `.gitignore`-regel beheert, en of dat al bestaat.
- Een gecommit bestand onder de oude defaults blijft leesbaar zolang het er staat: lezers in de
  worktree die een spec of plan zoeken (telemetry `findWrittenPlan`, `pr-open-points`) zoeken
  eerst onder `paths.*` en vallen terug op de oude map `docs/developer/planning/{specs,plans}` als
  die bestaat. De pusher leest anders, zie *Pusher*. Die terugval gaat weg met het slot-issue.

### `lighthouse post-artefact` zonder commit

Nu eist `post-artefact` een gecommit, schoon bestand en pusht het zo nodig (stap 2 en 3 in
`internal/postartefact`). Het metadata-veld `commit` is verplicht in `internal/protocol`, en de
kopregel van het comment linkt naar het bestand op die commit.

Nieuw:

- Stap 2 en 3 vervallen voor een bestand onder `paths.specs` of `paths.plans`: geen commit-eis,
  geen push.
- `commit` wordt optioneel in de metadata. Zonder `commit` heeft de kopregel geen bloblink en noemt
  hij de bestandsnaam. Oude comments met `commit` blijven geldig.
- Stap 5 (ongewijzigd) vergelijkt alleen nog de hash.
- Nieuw subcommando `lighthouse post-artefact fetch <nr> --kind spec|plan`: zet de nieuwste
  complete versie uit het issue terug als werkbestand onder `paths.*`, met de bestandsnaam uit de
  metadata (`file`). Een bestaand bestand met een andere hash wordt niet overschreven: exit 1 met
  een `artefact:`-regel. Dit is het herstelpad voor een nieuwe worktree.

*Aan de bouwer:* de exacte vorm van het subcommando (`fetch` als subcommando of `--fetch` als
vlag), zolang het één commando blijft.

### Overgang: oude en nieuwe map naast elkaar

Issues die al lopen, hebben een gecommitte spec of plan onder `docs/developer/planning/`. Tot het
slot-issue accepteren de schrijvers (`post-artefact`, `plan-review-record`, `spec-review-record`)
beide mappen. Voor een bestand onder de oude map blijft het oude gedrag: commit-eis, push,
`commit` in de metadata, sums via `git show`. Voor een bestand onder `paths.*` geldt het nieuwe
gedrag. De soort (spec of plan) volgt uit de map, in beide gevallen. *Mijn keuze.*

### Reviewrecords zonder commit

Nu verankert een reviewrecord het document aan een commit: `review.Start`
(`internal/review/record.go`) eist een gecommit document en zet `reviewed_sha` op `HEAD`;
`setDocSums` hasht via `git show <sha>:<pad>`; `planFile` in `internal/review/index.go` leest het
plan op `final_sha` of op `origin/<default>`.

Nieuw, voor een werkbestand:

- `reviewed_sha` en `final_sha` blijven de `HEAD` van de branch: de stand van de code tijdens de
  review. Ze verankeren het document niet meer.
- De sums (`<kind>_sha256_reviewed`, `_sha256_final`, `specs[].sha256`) komen uit de bytes van het
  werkbestand.
- Het record krijgt per document het veld `artefact_hash`: de 12-tekenhash die `post-artefact` in
  de comment-metadata zet. Daarmee is elke reviewronde te koppelen aan de versie in het issue.
- Bij `write` kopieert het record het werkbestand naar de recordmap in de datadir
  (`<kind>.md`, naast `record.json`). `planFile` leest het plan daar als het niet in git staat. Zo
  blijven `plan_tasks` en de plangrootte meetbaar nadat de worktree weg is.

`review-spec` en `review-plan` zeggen niet meer "commit eerst". *Mijn keuze*, als goedkoopste
manier om de koppeling van besluit 2 te houden zonder commit.

### Pusher: spec en plan uit het issue

`intentDocs` (`internal/pusher/pusher.go`) leest spec en plan nu uit de branch-commit, in de eigen
kale clone van de pusher. De worktree van een run is onbetrouwbare invoer, en de pusher leest daar
nooit een bestand. Nieuw: de pusher haalt de nieuwste complete versie van spec en plan uit de
artefactketen in het issue, via de forge, en behandelt die als data. De herkomst is dezelfde als
voorheen: de run schreef de branch, en de run post het comment. Een bestand onder de oude map in
de branch-commit blijft tijdens de overgang een bron. Geen keten en geen bestand: de intent-review
draait zonder spec en plan, en zegt dat in zijn uitvoer. *Besluit van de gebruiker.*

### Controller: werkbestand terug vóór de start

`dispatch.Relocate` controleert vóór de sessie dat het handoff-pad een bestand in de worktree van
de run is; anders wordt het `start_failed`. Alleen de lokale werkplek hergebruikt dezelfde
worktree; kenn-forge of een andere node krijgt een verse worktree zonder het gitignored bestand.
Nieuw: valt het handoff-pad onder `paths.specs` of `paths.plans` en ontbreekt het, dan haalt de
dispatcher het uit het issue vóór `Relocate`, met dezelfde code als `post-artefact fetch`. Dat
werkt op elke werkplek. Geen keten in het issue: `start_failed` met die reden, zoals nu bij een
ontbrekend pad. *Besluit van de gebruiker.*

### Skills

Alle wijzigingen in `pack/core/skills/`; daarna `init --upgrade` en de geïnstalleerde kopieën
committen (regel *Dogfood*).

- **`review-spec`, `review-plan`:** reviewen het werkbestand. Na elke ronde
  `lighthouse post-artefact <nr> <werkbestand>`, ook in een controller-run. Geen commit van spec of
  plan meer. De reviewrecords dragen `trajectory` zoals nu.
- **`start-issue`:** geeft `lighthouse config paths.specs`/`paths.plans` door zoals nu (de waarde
  verandert). Nieuw: heeft het issue een spec- of plancomment en de worktree geen werkbestand, dan
  haalt stap 3 het op met `post-artefact fetch`.
- **`write-handoff`:** het anker blijft het pad van het werkbestand. De post van stap 3 werkt
  zonder commit en pusht niets meer.
- **`superpowers:writing-plans` (aanwijzing via `start-issue` en `AGENTS.md`):** elk plan heeft
  een taak "Docs bijwerken": per area die het plan raakt, wat er in `docs/architecture/<area>.md`
  verandert, of waarom niets.
- **`write-pr`:** zie *Docs-rij*. Post vóór de PR de laatste versie van spec en plan met
  `post-artefact` (idempotent).
- **`close-issue`:** controleert de `Docs`-rij, zie *Docs-rij*. Wijzigt zelf geen docs; een rij die
  niet klopt, is een open criterium.

### `lighthouse architecture affected`

- Leest de front matter van alle area-docs onder `[paths] architecture`.
- Nieuw optioneel veld `paths:` in de front matter: een lijst globs relatief aan de repo, zoals
  `pack/core/**`. `lighthouse architecture check` valideert het: elke glob raakt minstens één
  gevolgd bestand, en een bestand valt onder hoogstens één area (via `packages:` of `paths:`).
- Bepaalt de gewijzigde bestanden: standaard de diff van `HEAD` tegen de merge-base met
  `origin/<default branch>`; met `--commit <sha>` de bestanden van die ene commit (voor een
  squash-commit na de merge).
- Wijst elk bestand toe aan de area van zijn package (`packages:`) of van zijn glob (`paths:`).
  Bestanden zonder area tellen niet mee.
- Uitvoer: één regel per geraakte area, `<area> <pad naar area-doc> touched|untouched`. Exit 0 als
  elke geraakte area `touched` is, 1 als er minstens één `untouched` is, 2 bij COULD NOT CHECK.
- Zonder `[paths] architecture` print het `off` en geeft exit 0, zoals `architecture check`.
  `write-pr` zet dan geen `Docs`-rij. Een repo zonder area-docs merkt niets van deze check.
  *Mijn keuze.*
- Een lege diff (zonder `--commit`: `HEAD` is de merge-base, zoals in een losgekoppelde checkout
  van `origin/<default>`) is exit 2 COULD NOT CHECK, nooit een stille 0. Zo kan de rij na de merge
  niet stil groen worden. *Mijn keuze.*
- De area-docs krijgen in deze PR hun `paths:`. Minimaal: `pack/core/**` onder `core`, de
  taalpakketten `pack/{go,python,shell,node,powershell,expo}/**` onder `packs`. *Aan de bouwer:*
  de verdeling van `ci/`, `web/`, `docs/site/` en `.github/` over `meta`, `server` en `product`,
  volgens de samenvattingen in `docs/architecture/README.md`.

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

`close-issue` draait na de merge hetzelfde commando met `--commit <squash-sha>` erbij, met dezelfde
`--except`-areas als de rij. Exit 1 is een open criterium. `lighthouse evidence run` krijgt de
squash-sha mee in zijn na-de-merge-modus en voegt `--commit <sha>` zelf toe aan een rij met
`lighthouse architecture affected` zonder `--commit`. De rij in de PR-body blijft ongewijzigd.
*Aan de bouwer:* hoe `evidence run` die sha krijgt (vlag of afgeleid van de PR). `close-issue` beoordeelt ook of de reden
in de AC-cel de uitsluiting draagt; een reden die dat niet doet, is een open criterium.

### Bewijslinks in de richtingsdocs

De 112 links naar `docs/developer/planning/` in `docs/developer/strategie.md` (17),
`docs/developer/uitgangspunten.md` (8) en `docs/developer/areas/*.md` (87) worden eenmalig
omgezet:

- Een bestandsnaam met `issue-<n>` wordt een link naar issue `<n>`
  (`https://github.com/CorneeldH/lighthouse/issues/<n>`).
- Een bestand zonder issuenummer wordt een link naar de PR die het toevoegde, gevonden met
  `git log --diff-filter=A` en het PR-nummer in de squash-subject.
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

- `internal/config` en `internal/repoconfig`: de defaults en hun tests.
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
  `internal/kpi/startissue_test.go`: gaan mee met de nieuwe default waar ze de default bedoelen.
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
- De verdeling van `ci/`, `web/`, `docs/site/` en `.github/` over de areas in `paths:`.
- Of `direction check` een link naar `planning/` een bevinding maakt.
- Hoe de KPI `paths` telt zonder commits.

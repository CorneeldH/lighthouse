# Een repo op een oude pakketversie krijgt een upgrade-issue (#475)

Issue: [#475](https://github.com/CorneeldH/lighthouse/issues/475). Milestone: *Controller: na een
teruggave zelf verder* (23).

## Waarom

De controller draait met een recente `lighthouse`-binary, maar de skills, hooks en instructies
komen uit de repo zelf (`.lighthouse/manifest.toml` en de geïnstalleerde kopieën). Binary en pakket
lopen zo stil uit elkaar. personal_ai_agent stond op `v0.9.0` terwijl `v0.22.0` uit was. De fix
van #394 (close-issue B7 stelt een vraag bij open criteria) kwam daar niet aan, en een issue werd
teruggegeven met precies de fout die #394 oploste. De mens moest het met de hand opnieuw starten.

Niemand ziet de achterstand. Het doel: de tick ziet hem, en de weg naar een upgrade-PR kost de
mens één handeling.

## Besluiten

1. **De tick meldt via een issue; de upgrade-PR komt uit een controller-run van
   `/lighthouse-upgrade`.** Dit herziet het besluit van 2026-11-22 (de controller opent zelf een
   upgrade-PR). De tick pusht niets en draait geen `init --upgrade`.
   Afgewezen:
   - *De tick opent zelf de draft-PR* (zoals de bumplane `pins lane`). Dat vraagt per repo een
     checkout, een push, tokenrechten, en een aparte route voor `.github/workflows/`:
     `pack/core/workflows` laat `init --upgrade` workflows schrijven, en de `workflow-push-gate`
     blokkeert die push in een controller-run. Het slaat ook de controles van `/lighthouse-upgrade`
     over (testgate, `check-instructions`, `No changes.`).
   - *Alleen melden, de PR blijft handwerk.* Dat laat de stap die het issue moest wegnemen bij de
     mens.
2. **Het issue komt op `To do`, niet op `Controller`.** De mens sleept het naar `Controller` om de
   run te starten. Een upgrade raakt alle skills van een repo tegelijk, en het moment is aan de mens
   (`strategie/S6`: een wijziging volgt op een menselijk besluit). De dispatcher merget de groene PR van de run daarna zelf, zoals bij elk issue op `Controller`
   (`mergeReady` in `internal/dispatch/decide.go`; `docs/tick.md` *Afloop* rij 7): het menselijke
   besluit is het slepen naar `Controller`, niet de merge. Besluit van 2026-12-08, na plan review.
   Afgewezen: *de tick zet het issue zelf op `Controller`*. Dat start een run die niemand koos.
3. **De melding is een staartstap van `tick`.** Afgewezen: een SessionStart-hook (ziet alleen wie
   toevallig een sessie opent; juist de controller-runs missen de fixes) en `doctor` (bestaat niet).
4. **Drempel: de binary is minstens één minor verder dan het manifest.** Vergelijk op
   `major.minor`; een verschil in alleen de patch telt niet. Bij `0.x` telt een hogere minor als
   verder, net als een hogere major.
5. **Eén issue per repo, rollend.** Er gaan soms meerdere minors per dag uit (v0.25.0 tot v0.28.0
   op 23 en 24 november). Een issue per versie zou ruis geven.

## Doelen

- Elk uur vergelijkt de tick per repo van `[dispatch] repos` de pakketversie van de default branch
  met de binary.
- Loopt een repo achter, dan staat er in die repo precies één open issue dat beide versies noemt,
  `lighthouse init --upgrade` als vervolgstap, en hoe de mens de run start.
- Een controller-run op dat issue levert een PR via `/lighthouse-upgrade`, zonder vraag aan
  de mens.
- Drempel en besluit staan in `docs/tick.md` en `docs/releasing.md`.

## Niet-doelen

- Geen `init --upgrade` of push door de tick.
- Geen merge door de run zelf (die merget nooit); de dispatcher merget de groene PR van de run zoals voor elk issue op `Controller`.
- Geen `self-update` in een controller-run: de binary van de host is het doel, niet iets om bij te
  werken.
- Geen melding voor repos buiten `[dispatch] repos`.
- Geen GitHub-beveiligingsinstellingen in de controller-run: init draait daar met het token
  verborgen, zoals stap 6.4 van `/lighthouse-upgrade` al doet.

## Anti-doelen

- Een issue dat terugkomt nadat de mens het sloot zonder upgrade, bij dezelfde minor.
- Een nieuw issue direct na de merge van de upgrade-PR, omdat de tick een verouderde lokale
  checkout las.
- Een vergelijking met een `dev`-build: de lighthouse-repo zelf staat op `version = "dev"` en hoort
  nooit een issue te krijgen.

## Ontwerp

### 1. Staartstap `proposePackUpgrades` in de tick

Een nieuwe stap in `runTickTail` (`internal/cli/tick.go`), naast `proposeVersionChanges`
(`internal/cli/tick_versions.go`), met hetzelfde patroon:

- **Ritme.** Hooguit eens per uur, met een eigen tijdbestand in de state-map (bv.
  `telemetry/last-pack-check`), ook geschreven na een mislukte kijk.
- **Per repo** uit de repos van deze tick, met de forge uit `ticked`. Een repo zonder forge deze
  tick telt als mislukking (logregel, `failed`), de andere gaan door.
- **Binaryversie:** `version.String()`. Is die `dev`, dan doet de stap niets en schrijft geen
  logregel (een dev-binary op de host is normaal tijdens ontwikkeling).
- **Pakketversie:** `version` uit `.lighthouse/manifest.toml` *zoals die op de default branch van
  origin staat*, niet de werkboom van `repo.Dir`. Na de merge van de upgrade-PR loopt de lokale
  checkout vaak achter; uit de werkboom lezen geeft dan direct een nieuw issue. Voorstel:
  `git -C <Dir> fetch origin <default>` en `git -C <Dir> show origin/<default>:.lighthouse/manifest.toml`,
  alleen het bovenste veld `version` gedecodeerd. `manifest.Read(root)` past hier niet: die leest
  van schijf en keurt elke unit streng af, zodat een oud manifest dat de huidige binary niet meer
  accepteert elk uur stil wordt overgeslagen, juist de repo die het issue het hardst nodig heeft.
  Een andere bron die hetzelfde garandeert mag ook (keuze van de
  bouwer).
- **Overslaan zonder issue,** met één logregel per repo: geen manifest, een manifest zonder
  `version`, `version = "dev"`, of een versie die niet te parsen is. Een overslag logt alleen en zet nooit `failed` (de lighthouse-repo
  staat op `dev` en zou anders elk uur een niet-nul exit geven).
- **Vergelijken** zonder de `v`, op `major.minor`, met `pins.ParseVersion` en `Version.Compare` of
  een kleine helper daarop. Een prerelease-binary (`v0.29.0-rc.1`) telt als `0.29`.

### 2. Het rollende issue

Drie machineregels in de body:

```text
<!-- lighthouse-pack-behind -->
<!-- lighthouse-pack-from: v0.9.0 -->
<!-- lighthouse-pack-target: v0.22.0 -->
```

`from` is de manifestversie op de default branch bij het aanmaken en verandert nooit meer;
`target` is de binaryversie en schuift mee (stap 1). Het afwijzingssignaal is forge-neutraal
(GitLab kent geen *not planned*-sluitreden): het staat in deze regels, niet in een sluitreden.
*(own choice after spec review, B-f1/A-f1/A-f2)*

`FindByMarker` zoekt op de eerste (de volledige regel, tot en met ` -->`) en levert ook PR's: de
stap filtert op `!IsPR` en neemt van de open issues het hoogste nummer. Per repo die achterloopt:

1. **Er is een open issue met de marker:** staat de doelversie daarin lager dan de binary, werk dan
   titel en versieregels van de body bij naar de binaryversie (`EditIssue`/`UpdateIssueBody`), ook als
   er al een run of PR op loopt; de rest van de body en de aangevinkte criteria blijven staan
   (`from` blijft ongewijzigd). Anders niets. Dat kan veilig, omdat de criteria geen versie noemen
   (zie *Tekst*).
2. **Geen open issue, wel gesloten:** elk gesloten issue met de marker (welke sluitreden ook:
   GitHub sluit standaard als *completed*, GitLab kent er geen) houdt een nieuw issue tegen als
   beide waar zijn: de manifestversie op origin is op `major.minor` niet hoger dan de `from` van
   dat issue (er is niet geüpgraded), en de binary is op `major.minor` niet hoger dan de `target`
   ervan (de mens wees deze minor af, of de upgrade-PR sloot het issue). Is het manifest wel
   voorbij `from` (een gedeeltelijke upgrade, of de binary ging verder tijdens de run) en loopt
   de repo nog achter, dan houdt dat issue niets tegen en komt er een nieuw issue. Geen
   `state_reason` nodig. *(own choice after spec review, B-f1/A-f1/A-f2)*
3. **Geen issue:** een nieuw issue (`CreateIssue`), daarna `AddToBoard` en `SetStatus` naar
   `To do`. Mislukt het bord, dan blijft het issue staan en geeft de tick een logregel
   (`failed`); bij de volgende kijk vindt hij het open issue en zet het bord niet opnieuw (geen
   reparatie van het bord: dat is board-sweep-terrein).

Loopt de repo niet (meer) achter, dan doet de stap niets. Een tweede open markerissue (handwerk) laat de stap onaangetast: het hoogste nummer telt. Het issue sluit via de gewone keten: de
upgrade-PR draagt `Refs #<nr>` met een Evidence-tabel (write-pr schrijft nooit `Closes`), en na de
merge sluit de closecheck het. Of de mens sluit het.

**Tekst.** In de taal van de repo (`[project] language`, `nl` of anders Engels), net als
`versionIssueText`. Titel: `Pakket loopt achter: v0.9.0 → v0.22.0` (en/nl-variant). De body
noemt:

- beide versies;
- dat de skills uit de repo komen, en welke fixes zo niet aankomen (één zin, met een link naar de
  release notes tussen beide versies);
- de vervolgstap: sleep het issue naar `Controller` voor een run van `/lighthouse-upgrade`, of
  draai `/lighthouse-upgrade` (of `lighthouse init --upgrade`) zelf;
- een sectie `### heading:acceptance_criteria` (de kop in de taal van de repo, via
  `.lighthouse/headings.toml`) met checkboxes die **geen versie noemen**, zodat een bijgewerkte
  doelversie (stap 1) ze niet breekt:
  - `.lighthouse/manifest.toml` staat op een hogere minor dan de `from` in de machineregel (dat
    blijft waar als de binary na de merge verder gaat);
  - `lighthouse init --upgrade` met het token verborgen gaf op de PR-head `No changes.` (het
    bewijs van de run staat in de Evidence-tabel; een latere binary kan bij de closecheck wel een
    diff geven, zie *Aan de bouwer*);
  - de testgate is groen (of is niet ingesteld, en dat staat in de PR);
  - `lighthouse check-instructions` is groen;
- de drie machineregels.

Zo bewijst `/lighthouse-write-pr` elk criterium in de Evidence-tabel, en kan de controle na de merge
(`/lighthouse-close-issue`, `docs/tick.md` *closecheck*) het issue sluiten.

Geen labels: het issue blokkeert niets en vraagt geen ontwerp. Geen milestone.

**Routering.** Een controller-run start met `/lighthouse-start-issue`; `lighthouse-route-issue`
vindt via poort 1 `/lighthouse-upgrade` als sluitende skill. Valt dat in de bouw onbetrouwbaar uit,
dan mag de body de skill expliciet noemen; een vaste route buiten route-issue om hoort er niet bij.

### 3. Controller-modus van `/lighthouse-upgrade`

Bron: `pack/core/skills/upgrade/{claude,agents}/SKILL.md`. Herkenning zoals in de andere skills:
de prompt eindigt op `(issue #<nr>, controller-run)`. In die modus:

| Stap | Interactief (blijft) | Controller-run |
|---|---|---|
| 1. Stand lezen | zoals nu | zoals nu; elke stop eindigt in een handoff met de reden in het notitieveld en `next: /superpowers:executing-plans <nr>` (het bestaande terugkeersignaal, zoals `review-spec` stap 6: de dispatcher plaatst dan zelf de 🤖 Teruggegeven), niet in chattekst |
| 2. Binary | `self-update` voorstellen | nooit voorstellen; werk met `B`, de binary van de run (in een devcontainer of op een node kan die ouder zijn dan die van de tick). `B` op `major.minor` niet hoger dan `M`: stop met die handoff, reden "de binary van de run is niet nieuwer dan het pakket" (een mens werkt de binary van de container of node bij). `B` hoger dan `M` maar lager dan de doelversie van het issue: upgrade naar `B` en noem in de PR dat het deels is; de tick opent na de closecheck een nieuw issue (stap 2, *completed*) |
| 3. Release notes | tonen | in de PR-body samenvatten; een mislukte fetch staat in de PR-body, stopt niet |
| 4. Worktree | zoals nu | de worktree van de run (`issue-<nr>-…`), geen tweede |
| 5. Upgrade | diff tonen, vragen | diff lezen; `refused:` is een stop; anders `init --upgrade --yes`, met het token verborgen (`env -u GH_TOKEN -u GITHUB_TOKEN GH_CONFIG_DIR=$(mktemp -d)`, plus `forge.token_env`) |
| 6. Bewijs | zoals nu | zoals nu; rood is een stop |
| 7. Commit en PR | vragen voor push | commit, dan `/lighthouse-write-pr` (`Refs #<nr>` met Evidence-tabel, zoals elke PR van de keten); raakt de diff `.github/workflows/`, dan de bestaande `push-workflows`-handoff |

De PR is een gewone PR van de run (de run merget niet; de dispatcher doet dat na groen, zoals voor elk issue op `Controller`). Het bewijs van stap 6 komt in de
Evidence-tabel.

Een pakketwijziging: dogfood-regel uit `AGENTS.md` (`init --upgrade` met het token verborgen,
installed copy committen, CI `No changes.`).

### 4. Documentatie

- `docs/tick.md`: een sectie *Pakketachterstand* na *Versiewissel*: ritme, bron van de versie,
  drempel (besluit 4), het rollende issue met de machineregels, `To do`, en dat de tick niets
  installeert of pusht.
- `docs/releasing.md`, *Upgrading* stap 3: de tick opent het issue; sleep het naar `Controller` of
  draai `/lighthouse-upgrade` zelf.
- `changelog.d/`: een fragment.
- Milestone 23 (na goedkeuring van deze spec): de Risks-regel "#475 meldt alleen; de upgrade blijft
  die skill" wordt "#475 meldt met een issue; de upgrade blijft die skill, ook in een
  controller-run". Onder *Nog niet vastgelegd* krijgt de #475-vraag `→ #475` (tick). De No-Go
  "Geen automatische `init --upgrade` in een projectrepo" blijft: de mens start de run door het issue naar `Controller` te slepen; de dispatcher merget daarna de groene PR.
- Issue #475: een comment dat het besluit van 2026-11-22 herzien is, met een link naar deze spec.

## Tests

- **Vergelijking** (tabel): manifest `v0.9.0` met binary `v0.22.0` meldt; gelijk meldt niet;
  `v0.22.0` met `v0.22.3` meldt niet; `v0.22.0` met `v0.23.0-rc.1` meldt; `dev` aan een van beide
  kanten meldt niet; binary ouder dan manifest meldt niet.
- **Staartstap** met de fakes van `tick_versions_test.go` (forge, `tickEnv.Now`, `StateDir`) en een
  ingespoten binaryversie (een testbinary is `dev`):
  - achter, geen issue: één `CreateIssue` met beide machineregels, `AddToBoard`, `SetStatus("To do")`;
  - achter, open issue met lagere doelversie: body bijgewerkt, geen nieuw issue;
  - achter, open issue met dezelfde doelversie: geen schrijfcall;
  - gesloten (elke sluitreden, ook zonder `state_reason`, zoals GitLab) met manifest nog op `from`
    en `target` gelijk aan de binary-minor: niets; met lagere `target`: nieuw issue;
  - gesloten met manifest voorbij `from` (gedeeltelijke upgrade), repo nog achter: nieuw issue;
  - een PR met de marker telt niet als issue; bij twee open markerissues telt het hoogste nummer;
  - bijwerken van een open issue behoudt de aangevinkte criteria en `from`;
  - overslag (`dev`, geen manifest) zet niet `failed`;
  - de body van een nieuw issue heeft de criteriasectie zonder versienummer erin;
  - tweede tick binnen het uur: geen forge-call;
  - manifest ontbreekt / `dev`: logregel, geen issue, de andere repos gaan door;
  - de pakketversie komt van de default branch van origin, niet uit de werkboom (een werkboom op
    `v0.9.0` met origin op `v0.22.0` meldt niet).
- **Skill:** het skillcontract (`internal/packcontract`) pint de controller-modusregels: geen
  `self-update`, `--yes` met het token verborgen, `refused:` stopt, `B` niet hoger dan `M` geeft
  de stop-handoff met `next: /superpowers:executing-plans`.

Mutatiecheck: draai de drempel om naar `>=` op patch, en laat de gesloten-issue-regel (de `from`-voorwaarde) weg; beide
moeten een test rood maken.

## Aan de bouwer

- De exacte bron van de origin-versie (fetch plus `git show`, of een forge-call die een bestand op
  de default branch leest), mits de anti-doelen gelden.
- De naam van het tijdbestand en de helper voor `major.minor`.
- De exacte Nederlandse en Engelse teksten van titel en body.
- Of de stap het fetchen deelt met een bestaande fetch in de tick.
- Een latere binary kan bij de closecheck van `Refs`-PR (`close-issue` B2a, die de Evidence-tabel
  opnieuw draait) een diff geven in `init --upgrade`; kies in het plan hoe dat criterium dan
  bewezen blijft (bv. de PR-head-run als bewijs). *(deferred, A-f3 deel 2)*

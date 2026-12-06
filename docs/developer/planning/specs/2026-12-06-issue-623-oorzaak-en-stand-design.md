# Fix-pr-prompt en Teruggegeven dragen oorzaak en stand (#623)

Issue: [#623](https://github.com/CorneeldH/lighthouse/issues/623). Geen milestone.

## Waarom

Als de controller een fix-pr-sessie start of een issue teruggeeft, kent de tick de oorzaak al.
Hij geeft die niet door. De volgende sessie, of de mens, moet de oorzaak zelf terugzoeken. Een
`MergeError` staat nergens op de PR. Een tweede fix-pr-ronde weet niet wat de eerste probeerde.
Een Teruggegeven toont sinds #624 de laatste assistent-tekst, maar niet de stand van de worktree.

Het doel lijkt op dat van de `issue-impact-scout`: de standaardfeiten staan meteen en compact
klaar, deterministisch, zonder dat een model hoeft te zoeken.

Verschil met #546: daar beoordeelt een read-only LLM-run de teruggave. Dit issue levert de feiten
die zo'n run, of een mens, als eerste nodig heeft.

## Besluiten over de ontwerpvragen

1. **De oorzaak per fix-pr-run komt in een nieuwe kolom `cause` in `runs`** (keuze A). De
   tick schrijft die kolom bij de claim. Hij staat los van de prompttekst. Oude rijen hebben geen
   `cause` en tonen "niet te lezen". Afgewezen: de oorzaak teruglezen uit de opgeslagen `Prompt`
   (B). Dan wordt de prompttekst een opslagformaat, en een wijziging van de tekst breekt het
   teruglezen.
2. **Een roborev-bevinding "keert terug" als hetzelfde bestand in meer dan één ronde een
   bevinding had** (keuze B). De tekst en het regelnummer tellen niet mee: roborev formuleert elke
   ronde anders, en regels schuiven na een fix. `detail` toont de bevindingen van de laatste ronde
   in zulke bestanden, met de tekst van de laatste ronde. Afgewezen: hetzelfde path én dezelfde
   tekst (A), omdat dat herhaling mist zodra roborev anders formuleert. Ook afgewezen: hetzelfde
   path met een regel in de buurt (C), omdat dat na een grotere fix onbetrouwbaar wordt.
3. **De git-stand van een run op een node komt via serve** (keuze A). Er komt geen nieuwe route:
   de bestaande `PathGit` (`nodeapi.GitState`) krijgt er velden bij. Een node met een oudere serve
   stuurt die velden niet mee, en dan staat er "niet te lezen". Afgewezen: alleen lokaal lezen
   (B), omdat dan elke teruggave van een node een gat heeft.

## Doelen

- De prompt van een fix-pr-start noemt de oorzaak. Bij `reason_merge_failed` noemt hij de tekst van
  `MergeError`.
- Vanaf de tweede fix-pr-run op een PR noemt de prompt per eerdere run de oorzaak en de uitkomst.
- Een 🤖 Teruggegeven uit de run-uitkomsten vult `detail` met de laatste tekst (bestaand, #624), de
  laatste toolaanroep, de git-status en de laatste commit van de worktree, en bij een
  permissienotitie de tool en het pad.
- Bij `reason_pr_roborev_ceiling` noemt `detail` de terugkerende roborev-bevindingen.
- `detail` blijft onder een vaste grens. Een veld dat de tick niet kon lezen, staat er als "niet
  te lezen".
- `docs/tick.md` beschrijft wat prompt en `detail` bevatten.

## Niet-doelen

- Oordelen of hervatten veilig is (#546).
- De Teruggegeven buiten de run-uitkomsten: startfout, eigen werk, `reason_state_lost` en de
  pusher-paden. Die houden `detail` leeg, zoals nu (`docs/tick.md`, *Apply*).
- De semantiek van `lastTextDetail` en de `started_at`-wacht van #624. Die blijven zoals ze zijn.
  Alleen een ontbrekend transcript toont nu `niet te lezen` in plaats van niets (zie *`detail`*).
- Een permissienotitie die niet te parsen is, als veld. Die run meet de tick nu niet, en dat blijft
  zo.
- De fix-pr-skill zelf (`pack/`). De prompt geeft de sessie feiten, en de skill blijft de forge
  lezen zoals nu.

## Anti-doelen

- Een `detail` die de comment onleesbaar maakt. Het blok is een samenvatting op één scherm, geen
  dump van `git status` of het transcript.
- Een leeg veld dat "niets aan de hand" suggereert terwijl de tick het niet kon lezen.
- Een prompt die niet meer eindigt op `(issue #<nr>, controller-run)`. De packcontract-tests
  (`internal/packcontract/review_test.go`, `writepr_test.go`) pinnen dat einde, en de skills lezen
  het.
- Extra I/O op elke tick voor elke open run, alleen voor een Teruggegeven die zelden komt.

## Aanpakken

De drie keuzes hierboven gaan over de opslag van de oorzaak, het herkennen van herhaling en de
node. Voor de vorm van het geheel is één aanpak verdedigbaar: decide blijft puur, en de I/O
gebeurt waar die al gebeurt.

- De oorzaak en de geschiedenis staan in `runs` en komen via `c.history` in decide. Decide bouwt
  de prompt.
- De laatste toolaanroep komt uit het transcript dat `runProbe.measure` al leest (`RunState`).
- De permissie staat al in `RunState.Permission`.
- De roborev-rondes komen uit de PR-comments die gather al leest voor `roborevState`.
- De git-stand leest apply, pas bij het posten van een Teruggegeven. Zo kost hij geen I/O per tick,
  en blijft decide puur.

## Ontwerp

### Kolom `cause` in `runs`

- Migratie `internal/store/migrations/0019_runs_cause.sql`: `ALTER TABLE runs ADD COLUMN cause
  TEXT NOT NULL DEFAULT ''`.
- `runs.Claim`, `runs.Row` en `runs.OpenRun` krijgen een veld `Cause`. Het formaat is
  `<headings-sleutel>` of `<headings-sleutel>: <argument>`, bijvoorbeeld `reason_merge_failed:
  Required status check "test" is failing`. Een fix-pr-claim zet het uit `fixPRStart.reason` en
  `.arg`. Elke andere claim laat het leeg.
- Een eerdere run met een lege `cause` toont "oorzaak niet te lezen". Dat zijn de rijen van vóór
  de migratie.
- Een opgeslagen sleutel die de draaiende binary niet kent (een sleutel die later is hernoemd of
  weggehaald, of een terugdraaiing na een nieuwere release) geeft ook "oorzaak niet te lezen". Decide
  zoekt de sleutel op zonder paniek, want `protocol.Heading` paniekt bij een onbekende sleutel
  (`internal/protocol/heading.go:13-16`). Een test pint dit. *(eigen keuze na spec-review, r1-f3)*

### De fix-pr-prompt

`issueCtx.fresh` bouwt nu `command + " (issue #N, controller-run)"`. Voor een fix-pr-start
(`decide.go`, het fix-pr-pad) wordt de prompt:

```text
/lighthouse-fix-pr 612
Oorzaak: merge geweigerd — Required status check "test" is failing
Eerdere fix-pr-runs op #612:
- run 1: PR rood → handoff
- run 2: merge geweigerd — … → teruggegeven: PR rood
(issue #598, controller-run)
```

- De eerste regel is het command. `apply.go` vervangt het command in de prompt
  (`strings.Replace(a.Prompt, a.Command, command, 1)`), dus het command blijft letterlijk in de
  prompt staan.
- `Oorzaak:` geeft de tekst van de headings-sleutel in `[project] language`, met het argument erachter.
  Het argument is begrensd (zie *Grenzen*).
- `Eerdere fix-pr-runs` staat er alleen vanaf de tweede run. Die regels gebruiken dezelfde filter
  als `fixPRRuns`: hetzelfde issue, `Command == "/lighthouse-fix-pr <pr>"` en geen `StartFailed`.
  De volgorde is die van `id`.
- De fix-pr-run die in dezelfde tick sluit en deze start uitlokt, telt mee. In `c.history` staat
  die run nog open (`Open`, lege `Outcome`). Decide kent zijn uitkomst wel: `Handoff`, want
  `c.fixPR` sluit hem zo. Zonder deze regel is de lijst bij run 2 leeg.
- De uitkomst is de tekst van `Outcome` uit de headings. Alleen bij `Returned` volgt `Reason`,
  letterlijk. Die kolom is bij het sluiten al in de taal van de repo gerenderd (`apply.go`,
  `closeReason`), en is dus geen headings-sleutel om opnieuw te vertalen. Bij een `Handoff` bevat
  `Reason` de trigger-sleutel `fixpr:<pr>:<sha>`. Die blijft weg.
- Het laatste stuk is ongewijzigd de suffix `(issue #N, controller-run)`.
- De kopjes (`Oorzaak:`, `Eerdere fix-pr-runs`) komen uit de headings (`lighthouse headings
  <key>`). Er komen dus geen Nederlandse literals in de Go-code.

### De laatste toolaanroep

- `workplace.Transcript` krijgt `LastTool string` (`json:"last_tool,omitempty"`) en `LastToolAt
  time.Time` (`json:"last_tool_at,omitzero"`). Beide zijn optioneel, dus een oudere node die ze
  niet stuurt, blijft compatibel.
- `scanWork` vult ze uit de nieuwste `tool_use`-block van een assistent-regel van het hoofdtranscript.
  Sidechains en subagents tellen niet mee, net als bij `LastText`.
- De vorm is `<tool> — <kern>`. De kern is `command` voor Bash, `file_path` voor Read, Edit en
  Write, `pattern` voor Grep en Glob, `skill` voor Skill, en `description` voor Agent. Elke andere
  tool krijgt alleen zijn naam.
- Dezelfde `started_at`-wacht als bij `LastText`. Een toolaanroep van vóór de start van de run telt
  niet.

### De git-stand

- `workplace.GitMeter` krijgt `Stand(ctx, workspaceID) (GitStand, error)`. Daarin staat
  `GitStand{Status string; LastCommit string}`.
- `GitStand` draagt geen tekst maar aantallen: `GitStand{Modified, Added, Deleted, Untracked int;
  LastCommit string; Measured bool}`, uit `git --no-optional-locks status --porcelain`. De
  bestandsnamen staan er niet in. `Measured` staat aan zodra de git-aanroep slaagde: zo is een
  schone werkboom (alle aantallen 0) te onderscheiden van een oude serve die de velden niet stuurt.
  De tekst (`schoon`, of `3 gewijzigd, 1 nieuw, 1 verwijderd`) wordt pas in apply gerenderd, met de
  headings in de taal van de repo. De node-route krijgt geen taal, dus `workplace` en `serve`
  bevatten geen tekst. *(eigen keuze na spec-review, r1-f2)*
- `LastCommit` is `git log -1 --format='%h %s'`.
- Het zelf-of-node-onderscheid bestaat al: `workplace.gitOf` en `localGit`
  (`internal/workplace/lifecycle.go:322-345`) kiezen daar tussen self en node voor `GitMeter`, en
  `Env.Workplace(repo, node, profile)` (`apply.go:32`) geeft apply al toegang tot `Lookup`. Dat patroon
  hergebruikt de bouwer, en dupliceert het niet in apply. Een nieuwe methode op `GitMeter` dwingt
  `localGit` en de test-fakes (`lifecycle_test.go`, `meterWP`) hem ook te implementeren.
- Lokaal (een run op self) is `GitMeter` bewust `ErrNotMeasurable` (`workplace/workplace.go`), en
  `dispatch.Env` heeft geen runner. Voor de stand krijgt `localGit` een `workplace.Runner` voor git.
  De git-aanroepen staan in `internal/workplace/git.go`, naast `Dirty`.
- Op een node gaat het via `PathGit`: `nodeapi.GitState` krijgt de aantallen, `LastCommit` en
  `Measured` erbij (`omitempty`). Stuurt een oudere serve die velden niet, dan is `Measured` uit en
  staat er "niet te lezen". Een git-fout geeft ook "niet te lezen" in `detail`, en nooit een fout die
  de post tegenhoudt.
- Apply leest de stand alleen voor een Teruggegeven van een issue-run uit de run-uitkomsten. Een
  niet-lege `Detail` is daarvoor geen merkteken. `Action` krijgt daarom een veld `RunReturn bool`,
  dat `runCtx.returned` zet voor een rij met een sessie. Apply leest de stand vlak voor
  `RenderReturned`. Is de workspace weg (`RunState.Gone`), dan staat er "niet te lezen".
- Omdat de git-regels pas in apply bekend zijn, bouwt decide het blok niet als één string. Decide
  vult op `Action` gestructureerde delen: laatste tekst, laatste tool, permissie, de roborev-regels
  en een `Gone`-vlag, elk al samengevoegd en begrensd per veld. Apply leest git en rendert het hele
  blok in één functie in `detail.go` (vaste volgorde, labels uit de headings, `detailTotalRunes`).
  Zo staan de git-regels op hun plaats in de volgorde en past de totaalgrens op het echte blok.
  De decide-goldens pinnen de gestructureerde delen, de apply-tests het gerenderde blok.
  *(eigen keuze na spec-review, r1-f1)*

### De permissie

Uit `RunState.Permission`, met dezelfde wacht als regel 16 in `docs/tick.md`: niet van vóór
`started_at`. De vorm is `<tool> — <pad>`. Zonder notitie blijft het veld weg.

Een notitie die niet te parsen is, bereikt decide nu niet. `ParsePermission` geeft een fout,
`runProbe.measure` geeft die door, en de tick meet de run die tick niet. Dat gedrag blijft zoals
het is. Het veld kent daarom geen "niet te lezen".

### De roborev-bevindingen per ronde

- Een ronde is een review-comment van de roborev-bot. Dat is een comment van `isRoborevBot` met
  `roborev-pr-comment`, dezelfde comments die `roborevState` leest. Gather leest de PR-comments al
  voor `roborevState`, en haalt uit dezelfde comments elke review. `roborev.Classify` parseert die
  tot bevindingen met `Path`, `Severity` en `Text`. Elke review-SHA is één ronde. De nieuwste
  review, die bij het plafond nog niet verwerkt is, telt als de laatste ronde.
- De `roborev-log`-regels zijn geen bron. Die hebben geen tekstveld (`path, line, severity,
  uitkomst, commit, reden`, `internal/roborev/record.go`), en bestaan alleen voor een ronde die een
  fix-pr-sessie al verwerkte.
- `forge.PR` krijgt `RoborevRounds []RoborevRound` (`json:",omitempty"`). Daarin staat
  `RoborevRound{SHA string; Findings []RoborevFinding}` en `RoborevFinding{Path, Severity, Text
  string}`.
- Bij `reason_pr_roborev_ceiling` neemt decide de bestanden die in meer dan één ronde een
  bevinding hadden. Daarvan toont hij de bevindingen uit de laatste ronde. Per bestand komt er één
  regel: `<path> (<n> rondes): <severity> — <tekst>`. Zijn het meer bevindingen dan er passen, dan
  volgt `… en <k> meer`.
- Een bevinding zonder path telt niet mee voor herhaling. Een review-comment die `Classify` niet als
  review herkent, maakt het hele veld "roborev-bevindingen niet te lezen".
- Per bestand toont de regel de eerste bevinding uit de laatste ronde waarin dat bestand een
  bevinding had, ook als dat niet de allerlaatste ronde is. Het rondeaantal telt ronden met een
  bevinding in dat bestand. Twee reviews met dezelfde SHA zijn één ronde. *(eigen keuze na
  spec-review, r1-f5)*

### `detail`

Een vaste volgorde, één regel per veld. Een label komt uit de headings.

```text
laatste tekst: …
laatste tool: Bash — go test ./internal/dispatch/...
git status: 3 gewijzigd, 1 nieuw
laatste commit: abc1234 feat(dispatch): …
permissie: Edit — internal/foo.go
roborev terug: internal/a.go (3 rondes): high — …
```

Wanneer een veld er staat:

| Bron | Gelezen, met inhoud | Gelezen, maar niets na `started_at` | Niet te lezen |
|---|---|---|---|
| transcript: laatste tekst en laatste tool | de waarde | veld weg | `niet te lezen`: `Transcript == nil`, `TranscriptUnmeasurable` of `Gone` |
| git: status en laatste commit | de waarde | n.v.t. | `niet te lezen`: git-fout, oude serve of `Gone` |
| permissie | de waarde | veld weg | n.v.t. (zie *De permissie*) |
| roborev | alleen bij `reason_pr_roborev_ceiling` | veld weg | `niet te lezen`: een review die `Classify` niet als review herkent |

- Elke Teruggegeven van een issue-run uit de run-uitkomsten krijgt dus ten minste de twee
  git-regels. Die komen uit apply, dus de apply-tests wijzigen. De decide-goldens wijzigen alleen
  door de nieuwe gestructureerde delen, ook voor de vroege teruggaven zoals
  `reason_start_uncertain`.
- Dit wijzigt de uitvoer van #624. Zonder transcript bleef `detail` tot nu toe leeg, en wordt het nu
  `laatste tekst: niet te lezen`. `lastTextDetail` en de `started_at`-wacht blijven zoals ze zijn.
- Een push-rij heeft geen sessie. Zijn Teruggegeven krijgt alleen het roborev-veld, en dat alleen bij
  `reason_pr_roborev_ceiling` (die kan via `pushOutcome` → `c.fixPR` ook van een push-rij komen).
  Transcript, git en permissie blijven weg; `RunReturn` staat daar uit.
- `laatste tekst` houdt de vorm van #624. Dat betekent: witruimte samengevoegd, ten hoogste 300
  tekens, en afgebroken op woordgrenzen rond 100 tekens per regel. Na het label volgen de
  afgebroken regels, de tweede en volgende met twee spaties ingesprongen.

### Grenzen

- Elk veld met één regel (ook `Oorzaak:`, het `MergeError`-argument, de eerdere-run-regels, de
  Bash-`command` en het permissiepad) heeft de witruimte samengevoegd vóór het wordt begrensd. Een
  heredoc-commit of een meerregelige merge-melding breekt dus geen regel. *(eigen keuze na
  spec-review, r1-f4)*
- Elk veld krijgt een vaste grens. `detailMaxRunes` (300) blijft gelden voor de laatste tekst. Elk
  ander veld krijgt `detailFieldRunes` (160). Roborev krijgt `detailRoborevRunes` (600).
- Het hele blok krijgt `detailTotalRunes` (1500), ruim onder de commentgrens van GitHub. Komt het
  blok erboven, dan kort de tick eerst roborev in, daarna de laatste tekst.
- De prompt blijft onder `protocol.PromptLimit` (#516). Het `MergeError`-argument wordt begrensd op
  `detailFieldRunes`, en de lijst met eerdere runs op het aantal van `maxFixPRRuns`.
- De constanten staan bij elkaar in `internal/dispatch/lasttext.go`, dat dan `detail.go` heet.

### Docs

`docs/tick.md` krijgt deze wijzigingen:
- Waar `docs/tick.md` de Teruggegeven-detail beschrijft (onder *Afloop*, rond regel 501) staat wat er
  in `detail` staat: velden, volgorde, grenzen en "niet te lezen".
- Bij de fix-pr-regel (regel 13) staat de vorm van de prompt.
- De kolom `cause` komt waar `docs/tick.md` de `runs`-kolommen noemt; staat er geen schema, dan bij de
  tekst over de fix-pr-claim. *(eigen keuze na spec-review, r1-f7)*

Daarnaast komt er een `changelog.d/`-fragment.

## Randvoorwaarden

- Decide is puur. Alles wat hij gebruikt, komt via `Input`, `RunState` of `c.history`.
- Goldens onder `internal/dispatch/testdata/decide/` pinnen de prompts. Elke fix-pr-golden
  verandert mee. Dat hoort bij deze wijziging.
- Tests die de fix-pr-prompt letterlijk pinnen, gaan mee: de fix-pr-goldens onder
  `internal/dispatch/testdata/decide/` en wat `internal/cli/tick_test.go` daarvan pint. Een test die
  de Teruggegeven-detail pint (`apply_test.go`) gaat mee door de git-regels.
- Artefacten zijn Nederlands. Code, comments en namen zijn Engels. Labels komen uit de headings.
- Voor een commit: `lighthouse imports check` naast `[test_gate] command`.

## Open voor het plan

- De fix-pr-skill (`pack/core/skills/fix-pr/claude/SKILL.md:81`) zegt dat een controller-run alleen het
  PR-nummer krijgt. Dat klopt na deze wijziging niet meer. De skill valt buiten deze spec; een
  eenregelige tekstfix (met `init --upgrade`) is een voorstel voor een eigen issue. *(r1-f8)*
- De Bash-`command` en het permissiepad komen in een issue-comment, die publiek kan zijn. Dat is een
  bekende blootstelling, geen redactie in deze spec. *(r1-f9)*

## Aan de bouwer

- De exacte headings-sleutels voor de labels en voor "niet te lezen".
- De volgorde van de taken, en of de migratie en de kolom als eerste commit gaan.
- Hoe de inkorting bij `detailTotalRunes` er precies uitziet, zolang roborev eerst wijkt.
- Of `GitStand` beter bij `GitMeter` hoort of een eigen interface krijgt. Het moet lokaal en op een
  node werken.

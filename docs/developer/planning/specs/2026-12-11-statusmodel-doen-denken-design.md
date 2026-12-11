# Statusmodel naar Doen en Denken: `needs_action` en `needs_session` — ontwerp

Issue: #868.

Vervangt de namen en rij 2–3 van de statustabel uit
[Statusmodel: vijf statussen in de flow](2026-11-24-statusmodel-mind-hands-design.md) (#588, §1 en
§2), en het veld `need` van de 🤖 Vraag uit
[Mens nodig als Vraag](2026-12-06-issue-546-mens-nodig-en-teruggave-onderzoek-design.md) (#546, §A1
en §A4). De assen, de blokkaderegel, de vormentaal en de rest van beide ontwerpen blijven staan.

Beantwoordt het open punt *Het statusmodel naar Doen en Denken* in de sectie *Bij mij* van de spec
`2026-12-11-serve-ui-geheel-design.md` (branch `fix-serve-ui-geheel`, nog niet op `main`).

## Waarom

De UI deelt wat op de mens wacht in twee stapels, naar wat de UI ermee kan (besluit van de gebruiker,
spec *serve-ui geheel*):

- **Doen**: kort, af te handelen in de UI. Eerst alles met een open 🤖 Vraag (de beslissingen),
  dan de handelingen.
- **Denken**: groot, alleen zien en doorlinken. Later (#795) start hier een sessie.

Het statusmodel deelt anders in. Een open *mind*-Vraag is nu status *needs mind*, terwijl de mens hem
in de UI beantwoordt; en `needs_mind` met een open vraag blijft *needs mind*. De namen *mind* en
*hands* zeggen wat de mens meebrengt, niet waar hij het afhandelt. De gebruiker wil dat de status de
indeling van de UI volgt, met namen die haar duidelijk maken, en dat er één woordenschat is: status,
label, sleutel en Vraag-veld.

## Doelen

- Twee mens-statussen die de stapels zijn: **`needs_action`** (Doen) en **`needs_session`**
  (Denken).
- Elke open 🤖 Vraag is `needs_action`, ook naast het label `needs_session` en ook met een blokkade.
- Labels en `[labels]`-sleutels heten zoals de status: `needs_action` en `needs_session`. `needs_mind`
  en `needs_hands` bestaan na de migratie nergens meer, ook niet als waarde van het Vraag-veld `need`.
- Eén regel voor Go en web, zoals nu: `issuestate.Of`, `issueState()` en `cases.json`.

## Niet-doelen

- Een nieuw label of een nieuwe as. De stapels volgen uit wat er al is (het mens-label en de
  🤖 Vraag). Het besluit van #588 (twee mens-labels) blijft staan.
- Een andere vormentaal, legenda-opbouw of andere board-statussen. Alleen namen veranderen.
- De UI van *Bij mij* zelf (stapels, knoppen). Die bouwt de spec *serve-ui geheel*; deze spec levert
  de status waarop ze staan.
- Andere teruggave-routes. Welke reden naar welk mens-label gaat, blijft gelijk.

## Anti-doelen

- **Twee regels voor de status.** Web en `lighthouse state show` geven voor elk issue dezelfde
  status.
- **Oude en nieuwe namen naast elkaar** na de migratie: geen `needs_mind`/`needs_hands` in
  `[labels]`, op de forge, in `cases.json`, in pack-skills of in UI-tekst.
- **Een oud label dat terugkomt.** Een tick met de oude binary die na de hernoeming `3-needs-mind`
  op een issue zet, maakt dat label op GitHub opnieuw aan. Dat mag niet kunnen.
- **Een stille alias.** De nieuwe binary leest geen oude sleutel als nieuwe; hij weigert met een fout
  die het migratiecommando noemt (zoals bij #588).

## Randvoorwaarden

- De statusregel staat in Go (`internal/issuestate/state.go`) en in de web
  (`web/src/lib/priorities/derive.ts`), getest op `tests/pack/fixtures/issue-state/cases.json`.
- Label-namen komen uit `[labels]` (`internal/repoconfig`, `internal/config`); skills lezen ze met
  `lighthouse config labels.<key>`.
- Pack-skills (`pack/core/skills/`) en hun geïnstalleerde kopie (`.claude/skills/`,
  `.agents/skills/`) veranderen samen (dogfood, `init --upgrade`).
- UI-tekst en protocol-sleutels zijn Engels; artefacten Nederlands.
- Drie repo's dragen de labels (11 december): lighthouse en personal_ai_agent met `3-needs-mind` en
  `3-needs-hands`, text-analysis met de defaults `needs-mind` en `needs-hands`. Alle drie hebben
  `[labels]` en `[paths].labels`.

## Aanpakken

**Namen.** Voor Denken lagen `needs_thinking`, `needs_shaping` en `needs_session` op tafel.
*`needs_thinking`* is vaag (bij een vraag denk je ook, en die staat in Doen). *`needs_shaping`* is te
smal (een losse keuze, een interactieve teruggave zoals #807) en is de naam die #588 net uitfaseerde;
`labelmigrate` behandelt hem als oude sleutel. Gekozen: **`needs_session`**: de mens moet een sessie
openen. Dat sluit aan op `reason_interactive`, op route-issue (dat het label leest als "interactief
oppakken") en op #795. Niet *needs_interactive*: het kaartlabel `interactive` betekent al "er loopt
een sessie" (bordstatus `In progress`).

**Labels mee of niet.**

1. **Alleen de status hernoemen**, labels blijven `needs_mind`/`needs_hands`. Geen migratie, maar
   twee woorden voor bijna hetzelfde. Afgewezen door de gebruiker.
2. **Labels, sleutels en Vraag-veld mee** — *gekozen.* Eén woordenschat; kost een migratie.

**Hoe de forge migreert.**

1. **Hernoemen op de forge** — *gekozen.* GitHub hernoemt een label in place (`PATCH
   /repos/{owner}/{repo}/labels/{name}` met `new_name`); het label blijft op elk issue. Twee calls per
   repo, geen moment met beide labels op een issue.
2. **Per issue opnieuw labelen** zoals #588 (nieuw erbij, oud eraf, oud weg). Afgewezen: nodig toen
   drie labels er twee werden; hier is het één op één, en een halve run laat issues met beide labels.
3. **Een alias-periode** in `[labels]`. Afgewezen om dezelfde reden als bij #588: geen andere
   gebruiker die later upgradet.

## Ontwerp

### 1. Namen

| Wat | Oud | Nieuw |
|---|---|---|
| status (Go `State`, web `IssueStateName`) | `needs_mind`, `needs_hands` | `needs_session`, `needs_action` |
| UI-tekst | *needs mind*, *needs hands* | *needs session*, *needs action* |
| `[labels]`-sleutel | `needs_mind`, `needs_hands` | `needs_session`, `needs_action` |
| label in deze repo en personal_ai_agent | `3-needs-mind`, `3-needs-hands` | `3-needs-session`, `3-needs-action` |
| ingebouwde default (`internal/config`) | `needs-mind`, `needs-hands` | `needs-session`, `needs-action` |
| Vraag-veld `need` | `mind`, `hands` | `decide`, `do` |
| `lighthouse ask --need` | `mind\|hands`, standaard `mind` | `decide\|do`, standaard `decide` |
| `question_need` in `/api/priorities` en de overview | `"mind"`, `"hands"` | `"decide"`, `"do"` |
| Go-velden | `Labels.NeedsMind`, `Labels.NeedsHands`, `protocol.NeedMind`, `protocol.NeedHands` | `Labels.NeedsSession`, `Labels.NeedsAction`, `protocol.NeedDecide`, `protocol.NeedDo` |

- Kleur blijft `FBCA04` voor beide labels; de forge-hernoeming laat kleur en beschrijving staan.
- **Het Vraag-veld krijgt eigen woorden.** `need` bepaalt de status niet meer (§2); het zegt alleen
  hoe de mens antwoordt: een keuze (`decide`) of iets doen en *gedaan* melden (`do`). `session` past
  daar niet: een Vraag staat altijd in Doen. *(eigen keuze)*
- **Oude Vraag-comments blijven leesbaar.** Comments op de forge veranderen niet. De parser leest
  `need: mind` als `decide` en `need: hands` als `do`, blijvend; de render schrijft alleen de nieuwe
  waarden (`decide` en leeg schrijven niets, zoals `mind` nu). Dat is lezen van geschiedenis, geen
  alias in de config. *(eigen keuze)*
- **`lighthouse ask --need mind|hands`** weigert met een fout die de nieuwe waarde noemt, en post
  niets (zoals een onbekende waarde nu). *(eigen keuze: geen alias, net als `[labels]`)*
- **Het veld `label:` van de 🤖 Onderzocht** (`internal/dispatch/instructions/investigate.md`,
  `RenderInvestigated`, `investigatedLabel` in `internal/dispatch/decide_investigate.go`) draagt een
  label-sleutel en gaat mee: `needs_session` of `needs_action`. Net als `need` leest de parser oude
  comments blijvend: `needs_mind` als `needs_session`, `needs_hands` als `needs_action`. Zonder die
  regel zou een oude `label: needs_mind` stil `needs_action` worden, want een onbekende waarde geeft
  `needs_action`. De default in `apply.go` volgt. *(eigen keuze na builder-check)*
- Het taxonomiebestand (`[paths].labels`) krijgt de nieuwe namen en sleutels; de omschrijvingen
  blijven (denken = wat/waarom nog niet scherp of één keuze blokkeert; doen = instellen, draaien,
  testen, oordelen). De zin "kan ik dit gewoon tegen de agent zeggen?" blijft de toets.

### 2. Statusregel

De eerste rij die past, wint:

| # | Status | Wanneer |
|---|---|---|
| 1 | `done` | het issue is gesloten |
| 2 | `needs_action` | een open 🤖 Vraag, van elke soort, ook met een blokkade |
| 3 | `needs_session` | het label `needs_session` |
| 4 | `needs_action` | het label `needs_action`, zonder blokkade |
| 5 | `active` | een run met `open` of `parked`; of Status `Controller`; of Status `In progress` zonder blokkade |
| 6 | `ready` | de rest (UI-tekst "to do") |

Wat verschuift ten opzichte van nu:

- **Een open *decide*-Vraag** (nu *mind*) is `needs_action`, niet meer *needs mind*.
- **`needs_session` met een open Vraag** is `needs_action`: de vraag gaat voor. Na het antwoord valt
  het issue terug op `needs_session`.
- `Input.QuestionNeed` speelt geen rol meer in `Of`. Het veld blijft in `Input` en in de API: de UI
  kiest er de antwoordvorm mee (spec *serve-ui geheel*). *(eigen keuze: laten staan, het is goedkoop
  en de UI heeft het nodig)*

Wat blijft: `Blocked` zoals nu (een blokkade is een kruis, geen status; `done` is nooit blocked;
`needs_session` en een open Vraag tonen het kruis; `needs_action`-label met blokkade valt door naar
rij 5/6). Een issue met `needs_session` of een open Vraag is nooit `active`.

`cases.json` krijgt minstens: open *decide*-Vraag → `needs_action`; open *do*-Vraag met blokkade →
`needs_action`, blocked; `needs_session` plus open Vraag → `needs_action`; `needs_session` plus
blokkade zonder Vraag → `needs_session`, blocked; `needs_action`-label met blokkade → `ready`,
blocked. Bestaande gevallen krijgen de nieuwe namen.

### 3. Vorm en volgorde

Alleen de namen veranderen; vorm per status blijft:

| Status | Vorm | Nummer onderstreept |
|---|---|---|
| needs session | stippelrand (was needs mind) | ja |
| to do | lichtgrijs | nee |
| active | strepen | nee |
| needs action | strepen met dichte rand (was needs hands) | ja |
| done | vol | nee |

- **Balk** (Milestones): done · needs action · active · to do · needs session.
- **Kanban** (#557): needs session · to do · active · needs action · done.
- **Binnen de kanbankolom *needs action***: eerst de issues met een open Vraag, dan die met alleen
  het label; daarbinnen prio-gewicht, zoals nu. Dit vervangt de tier in *needs mind* (vraag eerst,
  shaping daarna) in `statusTier`. *(eigen keuze, volgt "in Doen de beslissingen eerst")*
- **Legenda**, kop *Labels*: needs session · blocked · needs action.
- `lighthouse state show <nr>` print `state: #<nr> needs_session` of `needs_action`, met
  `, blocked` zoals nu.

### 4. Skills, triage, tick en jobs

Mechanisch: elke plek die `needs_mind` leest of zet, wordt `needs_session`; elke plek met
`needs_hands` wordt `needs_action`. Gedrag gelijk. Concreet:

| Waar | Nieuw |
|---|---|
| `lighthouse-route-issue` | `needs_session` → gate 4c (was `needs_mind`) |
| `lighthouse-start-issue` | na goedgekeurde spec gaat `needs_session` eraf |
| `lighthouse-write-issue` 3c/3e, `lighthouse-close-issue` | nieuwe sleutels |
| skills die `lighthouse ask --need hands` gebruiken | `--need do` |
| triage (`internal/triage`) | 4c zet `needs_session`; de invariant per as blijft |
| tick bij teruggeven (`docs/tick.md`, *Teruggegeven*) | `reason_needs_brainstorm`, `reason_interactive` → `needs_session`; de rest → `needs_action` |
| tick `heldByHuman` | `needs_session`, `needs_action`, `blocked_external` |
| controller-Vraag (§A2 van #546), `pusherQuestion`, `pushreply` | `need: do` |
| map-planned, archscan (`internal/scheduled/…`) | zetten `needs_session` |
| `lighthouse state label <nr> <key>` | sleutels `needs_session`, `needs_action` |
| `ci/literal-denylist.txt` | `3-needs-session` en `3-needs-action` erbij; de oude regels blijven |

### 5. Migratie

**Het commando.** `lighthouse labels migrate` (`internal/cli/labels.go`, `internal/labelmigrate`)
wordt de migratie van `needs_mind`/`needs_hands` naar `needs_session`/`needs_action`. De migratie van
#588 (`needs_shaping` e.a.) verdwijnt eruit: alle drie repo's zijn al over. *(eigen keuze)* De vorm
blijft: `--stage all|files|forge`, `--old key=name`, `--yes`.

- **Stage files**: het taxonomiebestand (de rijen `needs_mind` en `needs_hands` krijgen nieuwe naam
  en sleutel) en `[labels]` in `lighthouse.toml` (sleutels en waarden). Een waarde die eindigt op
  `needs-mind` krijgt hetzelfde voorvoegsel plus `needs-session` (`3-needs-mind` → `3-needs-session`);
  `needs-hands` idem naar `needs-action`; een andere waarde houdt zijn naam en krijgt alleen de nieuwe
  sleutel. *(eigen keuze, zoals de afleiding van #588)*
- **Stage forge**: per label één stap *rename* (oude naam → nieuwe naam). De forge-laag krijgt
  `RenameLabel(ctx, old, new)` voor GitHub (`PATCH …/labels/{name}` met `new_name`) en GitLab
  (`new_name` op de label-API; de bouwer controleert de GitLab-call). De plan-stappen
  `create-label`, `relabel`, `block`, `status` en `delete-label` vervallen.
  - Bestaat alleen de oude naam: hernoemen. Bestaat alleen de nieuwe: niets te doen (een herhaalde
    run). Bestaan beide (iemand maakte de nieuwe al): het commando stopt vóór elke schrijfactie en
    noemt beide; de mens ruimt op. *(eigen keuze)*
  - Oude namen: uit de oude sleutels in `[labels]`; na stage files uit `--old needs_mind=<naam>`;
    anders de oude defaults (`needs-mind`, `needs-hands`).
  - Tick gepauzeerd en tick-lock zoals nu (`lockPaused`): een lopende tick met de oude binary mag na
    de hernoeming geen oud label meer zetten (anti-doel).
- **Weigeren.** `config.OldLabelKeys` krijgt `needs_mind` en `needs_hands` erbij;
  `config.Load` en `repoconfig.LoadFile` weigeren ze met `OldLabelKeyError`, die
  `lighthouse labels migrate` noemt. De sleutels van #588 blijven op die lijst.

**Volgorde per repo.** De pauze duurt nooit over een review heen (de les van r3-f1 bij #588):

- **lighthouse zelf.** In de PR: de code, plus `labels migrate --stage files` op deze repo
  (`lighthouse.toml`, `docs/developer/labels.md`), plus `init --upgrade`; CI ziet de nieuwe sleutels.
  De tick draait door op de oude binary en de oude `main`. Bij de merge: tick pauzeren, mergen, nieuwe
  binary op de tick-host, `labels migrate --stage forge --old needs_mind=3-needs-mind --old
  needs_hands=3-needs-hands` vanuit de main checkout, pauze eraf.
  Vóór de pauze eraf gaat: de main checkout op de tick-host bijwerken (`git pull`), anders weigert
  de nieuwe binary ook lighthouse zelf.
- **personal_ai_agent en text-analysis**, in dezelfde pauze direct daarna: `labels migrate --stage
  forge` met hun oude namen, en `labels migrate --stage files` plus `init --upgrade` op een branch,
  via een PR. Hun CI heeft de dev-build van de merge nodig (`docs/releasing.md`). **De pauze gaat
  eraf zodra de forge van alle drie hernoemd is, niet pas na hun PR.** Tot hun PR gemerged en
  gepulld is, weigert de nieuwe binary hun config; een weigering schrijft niets, dus er komt geen
  oud label terug. Het plan controleert dat de tick zo'n weigering zichtbaar meldt (in de uitvoer
  van de tick en op `serve`) en niet stil overslaat; `collectOptions` in
  `internal/cli/tick_collect.go` valt nu bij een `config.Load`-fout stil terug. *(eigen keuze na
  builder-check)*
- **Andere machines.** Elke oude binary die de nieuwe `lighthouse.toml` leest, kent `needs_session`
  niet, valt terug op de oude default `needs-mind` en kan dat label op de forge opnieuw aanmaken.
  Dat geldt voor interactieve sessies op een andere machine, een binary in een devcontainer-image en
  CI die op een oude versie vastzit. In de pauze krijgt daarom elke machine
  `lighthouse self-update`; het plan somt de machines en images op. Na de pauze draait `labels
  migrate --stage forge` nog eens op elke repo. Die stopt als een oude naam terug is (zie *beide
  namen* hierboven) en dient zo als controle. *(eigen keuze na builder-check)*
- **Een nieuwe repo**: `init --labels` (`projectconfig.LabelTables`) schrijft de nieuwe sleutels.

### 6. Documentatie

`docs/priorities.md` (statusregel, vormentaal, balk, kanban, legenda), `docs/developer/labels.md`
(via stage files) en het pack-template daarvan, `docs/tick.md`, `docs/triage.md`, `docs/ask.md`,
`docs/architecture/` en `docs/site/` waar ze de namen noemen. Een fragment in `changelog.d/` noemt de
hernoeming en het migratiecommando.

De spec *serve-ui geheel* noemt in *Bij mij* `3-needs-mind`, `3-needs-hands` en `need: hands`. Die
krijgt de nieuwe namen bij haar eigen goedkeuring; deze spec raakt die branch niet.

## Opdeling

| | Inhoud | Hangt af van |
|---|---|---|
| a | **Regel**: rij 2 van §2 (elke open Vraag vóór het denklabel) en de tier in de kanban, nog onder de oude namen: een open *mind*-Vraag wordt status `needs_hands`. `Of`, `derive.ts`, `cases.json`, `docs/priorities.md`. Klein en los te reviewen. | — |
| b | **Hernoeming en migratie**: §1, §3 (namen), §4, §5, §6. Mechanisch, groot; de regel verandert niet meer. | a |

*(eigen keuze: een gedragswijziging niet verstoppen in een mechanische hernoeming van ruim honderd
bestanden.)* Tussen a en b staat een beslissing even onder *needs hands*; dat duurt tot b gemerged
is.

## Aan de bouwer

- De exacte GitLab-call voor `RenameLabel` en hoe de fake forge in de tests hem nabootst.
- Of `--old` bij stage forge de oude sleutelnamen (`needs_mind`) of een nieuwe vorm aanneemt, zolang
  `--help` en `docs/` het noemen.
- De volgorde van de hernoemingen binnen b (Go-velden, web-types, skills) en of b in meer dan één
  commit landt, zolang elke commit groen is.

## Keuzes die ik maakte

Neem deze door bij het lezen; de rest komt van de gebruiker.

1. Vraag-veld `need` krijgt `decide` en `do`, niet `session`/`action`.
2. De parser leest oude Vraag-comments (`mind`, `hands`) blijvend; `ask --need mind|hands` weigert.
3. `QuestionNeed` blijft in `Input` en de API, zonder rol in de status.
4. In de kanbankolom *needs action* staan open Vragen vóór het label.
5. `labels migrate` vervangt de migratie van #588 in plaats van die ernaast te houden.
6. Bij beide labelnamen op de forge stopt de migratie zonder te schrijven.
7. De afleiding van nieuwe namen (`3-needs-mind` → `3-needs-session`).
8. Eén tick-pauze bij de merge voor alle drie repo's; stage files zit al in de PR van lighthouse.
   De pauze gaat eraf na de forge-hernoeming, niet na de PR's van de andere repo's. Tot die PR's
   gemerged zijn, staan personal_ai_agent en text-analysis stil, en dat is zichtbaar.
9. Opdeling in a (regel) en b (hernoeming).
10. Het veld `label:` van 🤖 Onderzocht gaat mee. De parser leest oude waarden blijvend.
11. In de pauze krijgt elke machine `self-update`. Daarna volgt een controle-run op oude labels.

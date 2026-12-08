# Ontwerp: coverage-uitsluiting alleen met schuldissue, string-duplicatie als ratel-as

Datum: 2026-12-08 · Issue: #387 · Milestone: *Kwaliteitspoorten per taalpack* (#13)

## 1. Intent

De Python-ratel (`pack/python/scripts/quality/`) heeft twee gaten.

- **Stille coverage-uitsluiting.** `[coverage] exclude` in `quality-baseline.toml` haalt een map
  uit de diff-coverage-poort, zonder rekening. In paia stond `src/web/pages/` zo buiten de poort,
  met 9% dekking. Een uitsluiting is soms nodig om de poort bruikbaar te houden, maar zij is schuld,
  en schuld hoort een open issue te hebben.
- **Geen as voor string-duplicatie.** Een statuswaarde die negen keer letterlijk in één bestand
  staat, is een typo-val: één tikfout in één van de negen geeft stil verkeerd gedrag. Ruff en ty
  kennen deze as niet.

Dit ontwerp dicht beide gaten in de Python-ratel. Python-logica blijft hier Python: de uitbreiding
valt in `pack/python/`, buiten *Lighthouse zonder Python*.

## 2. Besluiten van de gebruiker

Uit de triage-comment op #387 (2026-11-19) en de brainstorm van 2026-12-08:

1. **Waar de live check draait.** `load()` controleert alleen het formaat van een uitsluiting. Alleen
   de armen die de uitsluitingen gebruiken, `coverage` en `nightly`, vragen live of het issue open
   is, via `lighthouse forge issue view`. Gesloten of onleesbaar is rood (fail closed). De arm
   `ruff` blijft zonder netwerk.
2. **Wat de duplicatieteller telt.** Alleen strings op plekken waar een tikfout stil misloopt:
   vergelijkingen, dict-sleutels in een literal, subscripts en `case`-patronen (§5.3).
3. **Hoe de teller meet.** Per bestand de voorkomens van elke literal die er drie keer of vaker
   staat; de som over alle bestanden van `python.lint_dirs`. `tighten` verlaagt hem, nooit omhoog.
4. **Formaat van een uitsluiting.** Een lijst van tabellen `{ path, issue }`; een kale string is een
   fout.
5. **Gereedschap.** Een eigen AST-teller op de stdlib, zonder nieuwe dependency.
6. **Scope.** Alleen het Python-pack. Go, Node en Expo krijgen een vervolgissue (§5.7).

## 3. Doelen, niet-doelen, anti-doelen

**Doelen**

- Een coverage-uitsluiting zonder issuenummer laat elke ratelarm falen die de baseline leest:
  `ruff`, `tighten`, `coverage` en `nightly` (`load()`). `show` leest de baseline niet en blijft zo:
  het is de bootstrap van een eerste baseline.
- Een uitsluiting met een gesloten, onbestaand of onleesbaar issue laat `coverage` en `nightly`
  falen.
- `[duplication] repeated_strings` is een teller die niet mag stijgen: `ruff` is rood bij een
  stijging, `show` toont de meting, `tighten` verlaagt.
- De teller onderscheidt statuswaarden en sleutels van idioom door de AST-context; de skilltekst
  legt uit welke contexten tellen en waarom.
- Tests bewijzen: een uitsluiting zonder issue faalt; een gesloten issue faalt; een nieuwe herhaalde
  statuswaarde laat de teller stijgen; idioom (docstring, logbericht, `encoding="utf-8"`) niet.

**Niet-doelen**

- Geen duplicatie-as voor Go, Node of Expo in dit issue.
- Geen check dat het issue *over* de uitgesloten map gaat: het nummer en de staat volstaan.
- Geen check dat het nummer een issue is en geen pull request: GitHub geeft een PR ook via het
  issues-endpoint terug, en de forge-laag filtert dat niet. Een open PR-nummer gaat dus door; na de
  merge is het `closed` en rood. *(Eigen keuze na spec-review, r1-f8.)*
- Geen live check in `ruff`, `show` of `tighten`.
- Geen poort per bestand of per literal: het is één teller, zoals `cognitive_over_15`.
- Geen migratie van bestaande baselines in gebruikersrepo's: dat is toepassingswerk daar.

**Anti-doelen**

- Een uitsluiting die stil blijft staan nadat haar issue gesloten is.
- Een check die bij een netwerkfout groen geeft.
- Een teller die met idioom volloopt, zodat een echte stijging in de ruis verdwijnt.
- Een `tighten` die de teller omhoog schrijft.

## 4. Benaderingen

**Live check op het issue**

| | Waar | Afweging |
|---|---|---|
| a *(gekozen)* | Formaat in `load()`, live in `coverage` en `nightly` | Alleen de armen die de uitsluiting gebruiken hebben netwerk nodig; `ruff` blijft offline. Een lokale `ratchet.py coverage` zonder netwerk is rood. |
| b | Live in elke `load()` | Eén regel, maar elke `ruff`-run vraagt netwerk en een token. |
| c | Formaat in `load()`, live alleen in `nightly` | Lokaal nooit netwerk, maar een gesloten issue valt pas 's nachts op, niet bij de PR. |

**Wat de teller telt**

| | Onderscheid | Afweging |
|---|---|---|
| a *(gekozen)* | Op AST-context: vergelijking, dict-sleutel, subscript, `case` | Telt precies waar een tikfout stil misloopt; idioom valt vanzelf weg. Een toewijzing `x.status = "done"` telt niet; de vergelijking die hem leest wel. |
| b | Alles, min docstrings, f-strings, berichten en een allowlist | Vangt meer, maar de allowlist is nooit af en brengt ruis. |
| c | Alles, met gedocumenteerde reden | Simpelst, maar idioom drijft de teller op. |

**Formaat van een uitsluiting**: lijst van tabellen (gekozen). Een aparte mapping `pad → issue`
kan uit de pas lopen met de lijst; een TOML-commentaar is niet te controleren, want `tomllib` leest
geen commentaar.

**Gereedschap**: eigen AST-teller (gekozen). Pylint `duplicate-code` zoekt gekopieerde blokken,
geen herhaalde literals. Semgrep telt niet per bestand en is een nieuwe gepinde dependency met
licentietoets. Ruff en ty hebben geen regel.

## 5. Ontwerp

### 5.1 Baselineformaat

```toml
[coverage]
min_diff_pct  = 90
min_total_pct = 64
exclude = [
  { path = "src/web/pages", issue = 644 },
]

[duplication]
repeated_strings = 37
```

- `exclude` blijft optioneel; zonder sleutel is er geen uitsluiting.
- Elk element is een tabel met precies de sleutels `path` (string) en `issue` (int > 0). Een
  ontbrekende of onbekende sleutel, een kale string, een `bool` als issue (`type() is not int`, zoals
  `_percentage`) of een issue ≤ 0 is een `BaselineError`. De melding bij een kale string toont het
  nieuwe formaat met dat pad, zodat de migratie één kopieerslag is.
- `path` moet bestaan, zoals nu (`baseline.py` `_exclude`).
- `[duplication]` is een verplichte sectie met precies één sleutel, `repeated_strings` (int ≥ 0),
  naar het patroon van `_complexipy_counter`. `load()` kent dan de secties `ruff`, `coverage`,
  `complexipy` en `duplication`.
- `Baseline.exclude` wordt een tuple van een kleine frozen dataclass `Exclusion(path: str, issue:
  int)`. `diffcov.diff_coverage` krijgt de paden (`tuple(e.path for e in baseline.exclude)`); diffcov
  zelf verandert niet.
- `Baseline` krijgt het veld `repeated_strings: int = 0`, achteraan met default, zoals
  `cognitive_over_15`.

### 5.2 Live check op de schuldissues

Een nieuwe functie, bv. `check_exclusion_issues(exclusions, lookup) -> list[str]`, geeft per
uitsluiting die niet deugt één regel terug:

- `lookup(issue)` roept `lighthouse forge issue view <nr> --field state` aan (timeout 60 s, zoals
  `run_gh`) en geeft de staat terug. GitHub en GitLab geven beide `open`/`closed` (GitLab's `opened`
  normaliseert de forge-laag al).
- `open` → in orde. `closed` → `coverage.exclude: <path> verwijst naar #<nr>, dat gesloten is — de
  schuld is afgelost of vergeten: haal de uitsluiting weg of open een nieuw issue`.
- Exit ≠ 0, timeout, `lighthouse` niet op het PATH of een andere waarde → `… #<nr> is niet te lezen:
  <reden>`. Fail closed.
- Zonder uitsluitingen geen enkele aanroep: een repo zonder `exclude` heeft geen netwerk nodig.
- `lookup` is injecteerbaar, naar het patroon van `gh` in `cmd_nightly`, zodat de tests geen forge
  raken.

`cmd_coverage` roept de check aan na `load()` en vóór het meten; elke regel is een failure, rc 1.
`cmd_nightly` doet hetzelfde aan het begin; bij een failure meldt het de regels en eindigt het rood,
maar het werkt de PR's van die nacht eerst af (geen vroege return die issues per PR overslaat). Of
dat laatste in de huidige stappen van `cmd_nightly` past, is aan de bouwer (§7).

Teksten van de ratel blijven Engels, zoals de rest van `ratchet.py`; de Nederlandse zinnen hierboven
zijn de strekking.

### 5.3 De duplicatieteller

Een nieuwe module `pack/python/scripts/quality/repeated_strings.py`, alleen stdlib (`ast`).

**Wat telt.** Een `ast.Constant` met een `str`-waarde, alleen in een van deze posities:

| Context | Voorbeeld |
|---|---|
| operand van `ast.Compare` (links of in `comparators`), ook als element van een tuple, lijst of set daar | `status == "pending"`, `x in ("open", "closed")` |
| sleutel in een `ast.Dict` | `{"status": …}` |
| `slice` van een `ast.Subscript` | `row["status"]` |
| `ast.MatchValue` in een `case`, ook binnen `MatchOr` | `case "pending":` |

Alles daarbuiten telt niet: docstrings, f-strings (`JoinedStr`), argumenten van aanroepen
(`logging`, `open(…, "r")`, `encoding="utf-8"`), toewijzingen, returns.

Een tuple als subscript-`slice` (`d["a", "b"]`) telt per element, net als bij `Compare`.

Twee nestingregels *(eigen keuze na spec-review, r1-f4)*:

- Een getelde positie telt overal, ook in het vervangingsveld van een f-string: `f"{row['status']}"`
  telt `"status"` als subscript. Alleen de letterlijke delen van een f-string (de `Constant`s direct
  in `JoinedStr.values`) tellen niet.
- In een `case` telt elke string-`MatchValue`, hoe diep ook genest (`MatchOr`, `MatchClass`,
  `MatchSequence`, `MatchMapping`), en ook elke string-sleutel van een `MatchMapping`
  (`case {"kind": "push"}` telt `"kind"` en `"push"`).

**Wat niet telt binnen die posities.** Geen allowlist; wel drie uitzonderingen:

- De lege string `""`: een vergelijking met `""` is een leegtetoets, geen statuswaarde.
- Alles in een annotatie: `arg.annotation`, `FunctionDef.returns`, `AnnAssign.annotation`. Een
  `Literal["pending"]` daar is geen stille typo-val: ty toetst hem. *(Keuze van de ontwerper, uit de
  builder-check.)*
- De `slice` van een subscript op `Literal` (`Name` `Literal` of een `Attribute` met attr
  `Literal`), ook buiten een annotatie, zoals in een type-alias `Status = Literal["open", "closed"]`.
  Zelfde reden. *(Keuze van de ontwerper.)*

**Meting.** Per bestand: tel de voorkomens per literal. Elke literal met ≥ 3 voorkomens draagt al
zijn voorkomens bij. `repeated_strings` = de som over alle `*.py`-bestanden onder
`python.lint_dirs`.

**Bestandsselectie.** `git ls-files --cached --others --exclude-standard -- <lint_dirs>`, gefilterd
op `*.py`, ontdubbeld. Zo volgt de teller `.gitignore`, net als complexipy, en meet hij lokaal en in
CI dezelfde bestanden. De selectie van complexipy zelf is niet te hergebruiken: complexipy loopt de
mappen zelf af. Een mislukte `git ls-files` is rood. *(Eigen keuze na spec-review, r1-f3.)*

**Fail closed.** Een bestand dat `ast.parse` niet leest, is een fout van de meting (rc 1 met het
pad), geen nul. Ruff vangt syntaxfouten al, maar de teller mag er niet stil overheen stappen.

**Python-versie.** `ast.parse` volgt de interpreter die `ratchet.py` start. Is die ouder dan de
syntax van het project (PEP 695, t-strings), dan is de meting rood. De melding noemt dan het pad,
de `SyntaxError` en `sys.version`, en raadt aan de ratel te starten met de Python van het project
(`uv run python .lighthouse/scripts/quality/ratchet.py …`). Geen `feature_version`-afleiding uit
`requires-python`: die kan nieuwere syntax niet lezen, alleen oudere weigeren. *(Keuze van de
ontwerper, uit de builder-check.)*

**Waar de duplicaten staan.** Bij een stijging noemt `ruff` per bestand de literals met ≥ 3
voorkomens en hun aantal (volgorde: §7), zodat de ontwikkelaar ziet waar hij een constante of
`Enum` kan maken.

### 5.4 De ratelarmen

| Arm | Wat verandert |
|---|---|
| `ruff` | meet `repeated_strings`; hoger dan de baseline is een failure met de plekken (§5.3); lager is een note `tighten`, zoals bij de ruff-tellers; de ok-regel noemt de stand |
| `show` | drukt `[duplication]` met `repeated_strings = <meting>` af |
| `tighten` | een stijging telt als `risen` (fail closed); lager schrijft de nieuwe waarde via een `_lower_*`-functie naar het patroon van `_lower_cognitive_counter`, nooit omhoog |
| `coverage` | live check (§5.2) |
| `nightly` | live check (§5.2) |

`BUMPABLE_FAILURE` herkent de nieuwe teller, op dezelfde manier als `cognitive_over_15`, zodat
`_failure_footer` zijn bestaande advies geeft ("Fix it in the code, or adjust quality-baseline.toml
in the same change …"). De tekst van de footer verandert niet. *(Eigen keuze na spec-review,
r1-f6.)*

### 5.5 Registers en tests

- `pack/SOURCES.toml` en `pack/python/levels.toml`: de nieuwe module, niveau `base`.
- `internal/packs/component_test.go` en `internal/packs/core_test.go`: de vaste bestandslijsten van
  `scripts/quality` krijgen de module.
- `docs/site/data/config.json`: noemt de nieuwe module `python.lint_dirs` (in code of docstring),
  dan komt zij bij de `readers` van die sleutel; ontvangt zij alleen de paden, dan een regel in
  `NOT_READERS` van `docs/site/test/config.test.mjs`. *(Spec-review, r1-f1.)*
- Elke baselinetekst in de tests krijgt `[duplication]` en het nieuwe `exclude`-formaat: `GOOD`
  (`test_ratchet.py`), `BASELINE` (`test_ratchet_integration.py`) en `nightly_baseline_text`
  (`test_ratchet_nightly.py`), naast de fixtures hieronder. *(Spec-review, r1-f2.)*
- `tests/pack/python/test_ratchet.py`: loader (kale string, ontbrekend issue, `bool`, ≤ 0, onbekende
  sleutel, sectie `[duplication]` ontbreekt of heeft een onbekende sleutel), live check (open,
  gesloten, onleesbaar, geen uitsluitingen = geen aanroep), `ruff` rood bij stijging, `tighten`
  verlaagt en schrijft niet omhoog. De bestaande fixtures (`BASELINE_WITH_COMMENTS`, `_bl`,
  `_repo_with_baseline`) krijgen het nieuwe formaat.
- Een nieuwe testmodule voor de teller: elke context van §5.3 telt; docstring, f-string, logbericht,
  `encoding="utf-8"`, toewijzing, `""`, een annotatie en een `Literal[...]`-alias tellen niet; een
  tuple-slice telt per element; een subscript in een f-string-vervangingsveld telt; een geneste
  `MatchValue` en een `MatchMapping`-sleutel tellen; een gitignored bestand telt niet; twee voorkomens tellen niet, drie wel en dragen
  alle drie bij; een nieuwe herhaalde statuswaarde laat de som stijgen; een onleesbaar bestand is
  rood.
- `tests/pack/python/test_ratchet_nightly.py`: een gesloten schuldissue maakt de nacht rood.

### 5.6 Documentatie en dogfood

- `pack/python/skills/python-standard/{claude,agents}/SKILL.md`: het nieuwe formaat van `exclude`,
  de verplichte `[duplication]`-sectie, wat de teller telt en waarom (statuswaarden en sleutels, geen
  idioom), dat de ratel draait met de Python van het project, en dat `coverage` en `nightly` zodra
  er een uitsluiting is een forge-token nodig hebben. In GitHub Actions is dat
  `GH_TOKEN: ${{ github.token }}` op de ratelstap, met `permissions: issues: read`; zonder token is
  de stap rood. *(Spec-review, r1-f7.)*
- `docs/host-assumptions.md:34` linkt naar regelnummers in `ratchet.py` en `baseline.py`; werk ze
  bij als ze verschuiven.
- Dogfood: `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init
  --upgrade </dev/null` en de geïnstalleerde kopieën committen.
- `changelog.d/issue-387-coverage-schuld-stringdup.md`, `type: changed`: een bestaande
  `quality-baseline.toml` met string-uitsluitingen of zonder `[duplication]` is rood tot hij is
  bijgewerkt; de melding zegt hoe. Ook: met een uitsluiting heeft de ratelstap in CI een forge-token
  nodig (zie de skilltekst).

### 5.7 Uitstroom

- Milestone #13, *Nog niet vastgelegd*, bullet "Welk gereedschap per pack voor duplicatie, …": de
  Python-helft is beslist (eigen AST-teller). Een vervolgissue voor Go (`goconst` in golangci-lint,
  al gepind), Node en Expo, via `/lighthouse-write-issue`; de bullet krijgt `→ #<nr>`.

## 6. Acceptatie

| Criterium uit #387 | Bewijs |
|---|---|
| Een coverage-uitsluiting zonder verwijzing naar een open issue laat de ratel falen; een gesloten issue ook | loadertests (kale string, geen issue) en live-checktests (gesloten, onleesbaar) in `test_ratchet.py`; nightly-test |
| String-duplicatie (≥ 3 in één bestand) is een teller die niet mag stijgen | `ruff`-test rood bij stijging; `tighten`-test verlaagt en schrijft niet omhoog |
| De teller onderscheidt statuswaarden en sleutels van idioom, of documenteert waarom niet | tellertests per context; skilltekst §5.6 |
| Tests: een uitsluiting zonder issue faalt; een nieuwe herhaalde statuswaarde laat de teller stijgen | idem |

Verificatie: `uv run pytest -n auto tests/pack/python/`, `go test ./internal/packs/
./internal/initcmd/ ./internal/packcontract/`, `lighthouse imports check`, en de dogfood-init met
`No changes.` na de commit.

## 7. Aan de bouwer

- De precieze Engelse meldingen van de ratel.
- Of `check_exclusion_issues` in `baseline.py`, in `ratchet.py` of in de nieuwe module komt; houd
  `baseline.py` vrij van subprocessen als dat kan.
- Hoe `cmd_nightly` de live check inpast zonder de PR-afhandeling van die nacht over te slaan.
- Volgorde en afkapping van de plekkenlijst bij een stijging (§5.3); `MAX_LOCATIONS` geldt al voor
  de andere tellers.

# Coverage-uitsluiting met schuldissue en string-duplicatie als ratel-as — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** De Python-ratel eist een open schuldissue bij elke coverage-uitsluiting en krijgt een teller `repeated_strings` die niet mag stijgen.

**Architectuur:** `baseline.py` valideert het nieuwe formaat (`exclude = [{ path, issue }]`, sectie `[duplication]`) en blijft vrij van subprocessen. Een nieuwe stdlib-module `repeated_strings.py` meet met `ast`. `ratchet.py` koppelt de meting aan `ruff`/`show`/`tighten` en de live issuecheck aan `coverage`/`nightly`.

**Tech Stack:** Python 3.11+ (stdlib `ast`, `tomllib`), pytest, Go-tests voor de pack-registers, `lighthouse forge issue view`.

**Spec:** [`../specs/2026-12-08-issue-387-coverage-schuld-stringdup-design.md`](../specs/2026-12-08-issue-387-coverage-schuld-stringdup-design.md)

## Global Constraints

- Alleen `pack/python/`; geen Go-, Node- of Expo-ratel (§2.6).
- Code, meldingen en docstrings van de ratel zijn Engels; skilltekst onder `pack/**` Engels (`code_language_paths`), changelog Nederlands (`[project] code_language = "en"`, `language = "nl"`).
- Nieuwe dependency: geen (alleen stdlib).
- Een uitsluiting is een tabel met precies `path` (string) en `issue` (int > 0, `type() is not int` weigert `bool`). Kale string = `BaselineError` met het nieuwe formaat voor dat pad in de melding.
- `[duplication]` is verplicht, precies één sleutel `repeated_strings` (int ≥ 0). `load()` kent de secties `ruff`, `coverage`, `complexipy`, `duplication`.
- Live check alleen in `coverage` en `nightly`: `lighthouse forge issue view <nr> --field state`, timeout 60 s; `open` = ok; `closed`, exit ≠ 0, timeout, `lighthouse` niet op PATH of andere waarde = failure (fail closed). Zonder uitsluitingen geen aanroep.
- Teller telt een `ast.Constant` met `str`-waarde alleen in: operand van `Compare` (ook als element van tuple/lijst/set daar), sleutel in `Dict`, `slice` van `Subscript` (tuple-slice per element), `MatchValue` in `case` (elke diepte, plus string-sleutels van `MatchMapping`). Nooit: `""`, annotaties (`arg.annotation`, `returns`, `AnnAssign.annotation`), de `slice` van een subscript op `Literal` (`Name` of `Attribute` met attr `Literal`), letterlijke delen van een f-string (de velden in `JoinedStr.values` tellen wel mee in getelde posities).
- Meting: per bestand elke literal met ≥ 3 voorkomens draagt al zijn voorkomens bij; som over alle `*.py` onder `python.lint_dirs`. Bestandsselectie `git ls-files --cached --others --exclude-standard -- <dirs>`, gefilterd op `*.py`, ontdubbeld.
- Onleesbaar bestand of mislukte `git ls-files` = rc 1 met het pad (nooit nul). Bij `SyntaxError` noemt de melding pad, fout, `sys.version` en `uv run python .lighthouse/scripts/quality/ratchet.py …`.
- `tighten` verlaagt `repeated_strings`, schrijft nooit omhoog; een stijging is `risen`.
- Elke commit: `lighthouse imports check` naast `[test_gate] command`; Conventional Commits; nooit `--no-verify`.

## Review Focus

Invoerklassen die de spec stilzwijgend laat; elke regel krijgt een test in de genoemde taak.

1. `{**other, "k": 1}` in een dict: `ast.Dict.keys` bevat `None`; mag niet crashen en telt niet (Taak 2).
2. Bestand dat `git ls-files` noemt maar niet meer op schijf staat (verwijderd, nog niet gestaged): overslaan, geen crash (Taak 2).
3. Bestand met ongeldige bytes of een niet-UTF-8 coding-declaratie: `ast.parse(bytes)` leest de declaratie; een echte decodeerfout is rood met pad (Taak 2).
4. `lookup` geeft `"open\n"` (veldoutput eindigt op newline) of `"OPEN"`: strippen en lowercase, dan `open` (Taak 4).
5. Twee uitsluitingen met hetzelfde issue: één forge-aanroep per uniek nummer, nog steeds één regel per uitsluiting bij `closed` (Taak 4).

---

### Task 1: Baselineformaat en alle bestaande fixtures

**Files:**
- Modify: `pack/python/scripts/quality/baseline.py`
- Modify: `pack/python/scripts/quality/ratchet.py` (de twee aanroepen van `diffcov.diff_coverage` met `baseline.exclude`; `diffcov.py` zelf verandert niet)
- Test: `tests/pack/python/test_ratchet.py`, `tests/pack/python/test_ratchet_integration.py`, `tests/pack/python/test_ratchet_nightly.py`

**Interfaces:**
- Produces: `baseline.Exclusion(path: str, issue: int)` (frozen dataclass); `Baseline.exclude: tuple[Exclusion, ...]`; `Baseline.repeated_strings: int = 0` (laatste veld); constante `baseline.DUPLICATION_KEY = "repeated_strings"`.
- Consumes: niets.

- [ ] **Step 1: Fixtures naar het nieuwe formaat.** In `test_ratchet.py` krijgen `GOOD`, `BASELINE_WITH_COMMENTS` en de helpers `_bl` / `_repo_with_baseline` `exclude = [{ path = "src/generated/", issue = 644 }]` (pad zoals nu in `GOOD`) en een sectie `[duplication]\nrepeated_strings = 37\n`. `BASELINE` in `test_ratchet_integration.py` en `nightly_baseline_text` in `test_ratchet_nightly.py` krijgen alleen de sectie `[duplication]`, géén `exclude` (hun fixture-repo's hebben geen `src/generated/`, en een uitsluiting zou in `nightly` de echte issuecheck aanroepen). In `test_ratchet.py:72` wordt `assert result.exclude == ("src/generated/",)` een assert op `(baseline.Exclusion("src/generated/", 644),)`. Waar tests `Baseline(...)` direct bouwen met `exclude=(...)`, wordt dat `(baseline.Exclusion(path, issue),)`.
- [ ] **Step 2: Nieuwe loadertests (falend)** in `test_ratchet.py`, elk met `pytest.raises(bl.BaselineError, match=…)`:
  - `test_load_reads_exclusions_with_issue`: `result.exclude == (bl.Exclusion("src/generated/", 644),)` en `result.repeated_strings == 37`.
  - `test_load_rejects_bare_string_exclude`: `exclude = ["src/generated/"]`; `match` bevat `{ path = "src/generated/", issue = <nr> }`.
  - `test_load_rejects_exclude_without_issue`, `…_with_bool_issue` (`issue = true`), `…_with_issue_zero`, `…_with_unknown_key` (`why = "x"`).
  - `test_load_rejects_missing_duplication_section` (`match="\\[duplication\\]"`), `test_load_rejects_unknown_duplication_key`, `test_load_rejects_negative_or_bool_repeated_strings`.
  - `test_load_still_rejects_exclude_path_that_does_not_exist`.
- [ ] **Step 3: Draai** `uv run pytest -q tests/pack/python/test_ratchet.py -k "load"`. Verwacht: nieuwe tests FAIL.
- [ ] **Step 4: Implementeer in `baseline.py`:** `Exclusion`, `_exclude(section, repo_root) -> tuple[Exclusion, ...]` (per element: dict met exact `{path, issue}`; kale string geeft de migratiemelding; pad moet bestaan), `_duplication_counter(section: object) -> int` naar het patroon van `_complexipy_counter`, sectielijst in `load()` uitbreiden. In `ratchet.py` worden beide `exclude=baseline.exclude` / `baseline.exclude` aanroepen van `diffcov.diff_coverage` `tuple(e.path for e in baseline.exclude)`.
- [ ] **Step 5: Draai** `uv run pytest -q -n auto tests/pack/python/`. Verwacht: PASS (ook de bestaande tests met de nieuwe fixtures).
- [ ] **Step 6: Commit** `feat(python): coverage-uitsluiting als { path, issue } en sectie [duplication] in de baseline (#387)`.

### Task 2: De teller `repeated_strings.py`

**Files:**
- Create: `pack/python/scripts/quality/repeated_strings.py`
- Create: `tests/pack/python/test_repeated_strings.py`
- Modify: `pack/SOURCES.toml`, `pack/python/levels.toml`, `internal/packs/component_test.go`, `internal/packs/core_test.go`
- Modify (alleen als `node --test docs/site/test/config.test.mjs` rood is): `docs/site/data/config.json` of `NOT_READERS` in `docs/site/test/config.test.mjs`

**Interfaces:**
- Produces:
  - `class RepeatedStringsError(Exception)` — bericht bevat het pad.
  - `count_literals(source: bytes | str, path: str = "<string>") -> collections.Counter[str]` — alle getelde literals van één bestand (zonder drempel); `SyntaxError`/`ValueError`/`UnicodeDecodeError` wordt `RepeatedStringsError`.
  - `THRESHOLD = 3`
  - `@dataclass(frozen=True) class Measurement: total: int; repeats: dict[str, dict[str, int]]` (pad → literal → aantal, alleen literals ≥ `THRESHOLD`).
  - `measure(root: Path, dirs: Sequence[str]) -> Measurement`; `RepeatedStringsError` bij mislukte `git ls-files`.
  - `locations(measurement: Measurement, limit: int) -> str` — regels `    <pad>: "<literal>" x<n>`, gesorteerd op pad dan aantal aflopend, afgekapt met `… and N more` (zelfde stijl als `ratchet._locations`).
- Consumes: niets.

- [ ] **Step 1: Falende tests** in `test_repeated_strings.py`; helper `lits(src)` = `count_literals(textwrap.dedent(src))`. Assertions op `lits(...)["pending"]` enz.:
  - telt (elk één test): `status == "pending"`; `x in ("open", "closed")`; `{"status": 1}`; `row["status"]`; `d["a", "b"]` telt `a` en `b`; `case "pending":`; `case "a" | "b":`; `case Point(kind="x")` telt `x` (een `MatchValue` in `MatchClass.kwd_patterns`, spec §5.3) maar niet de attribuutnaam `kind`; `case [1, "x"]` telt `x`; `case {"kind": "push"}` telt `kind` en `push`; `f"{row['status']}"` telt `status`.
  - telt niet: docstring; `f"pending {x}"`; `log.info("pending")`; `open(p, encoding="utf-8")`; `x = "pending"`; `return "pending"`; `x == ""`; `def f(a: "Foo") -> "Bar"`; `x: Literal["a"] = ...`; `Status = Literal["open", "closed"]`; `Status = typing.Literal["open"]`.
  - Review Focus 1: `{**base, "k": 1}` crasht niet en telt alleen `k`.
  - `test_syntax_error_names_path_version_and_advice`: `RepeatedStringsError`, `match` bevat pad, `sys.version` en `uv run python`.
  - Review Focus 3: bytes een echte 0xff-byte: `b"# coding: utf-8\nx = '" + bytes([0xff]) + b"'\n"` (een backslash-escape parseert wel) → `RepeatedStringsError` met pad.
  - `measure` met `tmp_path` als `git init`-repo (helper `_git_repo(tmp_path, files)`): twee voorkomens → `total == 0`; drie → `total == 3` en `repeats["a.py"]["pending"] == 3`; twee literals elk drie keer → 6; drie over twee bestanden (2 + 1) → 0 (per bestand); `.gitignore`d bestand telt niet; ongetrackt bestand telt wel; Review Focus 2: bestand gestaged en daarna van schijf verwijderd → overslaan; geen `.py` (`x.txt`) telt niet; mislukte `git ls-files` (`root` is geen repo) → `RepeatedStringsError`.
  - `test_new_repeated_status_raises_total`: meet, voeg een derde voorkomen toe, meet opnieuw: `total` stijgt.
  - `test_locations_truncates`: limit 1 bij twee regels bevat `… and 1 more`.
- [ ] **Step 2: Draai** `uv run pytest -q tests/pack/python/test_repeated_strings.py`. Verwacht: FAIL (module bestaat niet).
- [ ] **Step 3: Implementeer** de module. Aanpak: één `ast.NodeVisitor` met een expliciete "geteld" set van node-id's is niet nodig; loop `ast.walk` over de boom, verzamel per positie-type de kandidaat-`Constant`s via een helper `_strings(node)` die tuple/lijst/set recursief uitpakt, en sla annotaties en `Literal`-subscripts over door eerst de `id()`s van alle `Constant`s binnen die subbomen te verzamelen in een `skip`-set. `Dict.keys` kan `None` bevatten. `MatchValue.value` en `MatchMapping.keys` zijn `Constant`s. Parse met `ast.parse(source, filename=path)`; `measure` leest `path.read_bytes()`. `git ls-files` via `subprocess.run(["git", "-C", str(root), "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", *dirs], capture_output=True, text=True, check=False)`; splits de uitvoer op NUL (zonder `-z` quoot `core.quotePath` niet-ASCII namen en worden die stil overgeslagen); bestandsnamen ontdubbeld, bestaande bestanden alleen. Noem de config-sleutel `python.lint_dirs` niet in de module (de paden komen als argument).
- [ ] **Step 4: Draai** `uv run pytest -q tests/pack/python/test_repeated_strings.py`. Verwacht: PASS.
- [ ] **Step 5: Registers.** Voeg `scripts/quality/repeated_strings.py` toe (niveau `base`, alfabetische plek) aan `pack/python/levels.toml`, `pack/SOURCES.toml` (zelfde blokvorm als `ratchet.py`, kopieer het blok van `prcov_issues.py` en pas `path` aan) en beide Go-lijsten (`component_test.go` map, `core_test.go` lijst met `.lighthouse/scripts/quality/repeated_strings.py`).
- [ ] **Step 6: Draai** `go test ./internal/packs/ ./internal/initcmd/ ./internal/packcontract/ ./internal/repopins/` en `node --test docs/site/test/config.test.mjs`. Verwacht: PASS. Is de config-test rood door `python.lint_dirs` of een ander sleutelwoord in de module, pas de module aan (voorkeur) of voeg een `NOT_READERS`-regel met reden toe.
- [ ] **Step 7: Commit** `feat(python): teller voor herhaalde string-literals (#387)`.

### Task 3: De teller in `ruff`, `show` en `tighten`

**Files:**
- Modify: `pack/python/scripts/quality/ratchet.py`
- Test: `tests/pack/python/test_ratchet.py`

**Interfaces:**
- Consumes: `repeated_strings.measure(root, dirs) -> Measurement`, `repeated_strings.locations(m, limit) -> str`, `RepeatedStringsError`, `baseline.DUPLICATION_KEY`, `Baseline.repeated_strings` (Taak 1, 2).
- Produces: `ratchet.judge_duplication(baseline: Baseline, measurement: repeated_strings.Measurement) -> tuple[list[str], list[str]]` (failures, notes); `ratchet._lower_counter(lines: list[str], key: str, measured: int) -> list[str]`; `rewrite_baseline(..., repeated_strings: int | None = None)`.

- [ ] **Step 1: Falende tests** in `test_ratchet.py`:
  - Eerst `_stub_measurements` (test_ratchet.py:418) uitbreiden: patch ook `ratchet.repeated_strings.measure` (standaard een meting met totaal 0, optioneel instelbaar). De bestaande `cmd_ruff`/`cmd_show`/`cmd_tighten`-tests draaien op een kale `tmp_path` zonder git-repo; zonder stub geeft de echte meting `RepeatedStringsError` en worden ze rood. Maak de meting daarvoor nooit fail-open.
  - `test_judge_duplication_fails_on_rise`: baseline 37, meting 38 → één failure die begint met `repeated_strings: 37 -> 38 (+1)` en de plekken bevat; `BUMPABLE_FAILURE.match(failure)` is waar.
  - `test_judge_duplication_note_when_lower`: 37 → 30 → note `repeated_strings: 37 -> 30; the baseline can go down`, geen failure.
  - `test_judge_duplication_equal_is_silent`.
  - `test_rewrite_baseline_lowers_repeated_strings` (op `BASELINE_WITH_COMMENTS`, wijzigingen `["repeated_strings: 37 -> 30"]`, kolombreedte behouden), `…_never_raises_repeated_strings` (tekst ongewijzigd, geen changes), `…_without_repeated_strings_is_untouched`.
  - `test_failure_footer_gives_bump_advice_for_repeated_strings`.
  - `test_cmd_ruff_red_on_rise_and_names_places`, `test_cmd_show_prints_duplication_section`, `test_cmd_tighten_refuses_on_risen_repeated_strings` en `test_cmd_tighten_writes_lower_repeated_strings`: in de bestaande teststijl van de `cmd_*`-tests (monkeypatch `ratchet.count_ruff`, `count_complexipy` en `repeated_strings.measure`).
  - `test_cmd_ruff_fails_closed_on_repeated_strings_error`: `measure` gooit `RepeatedStringsError("x.py: …")` → rc 1, pad op stderr.
- [ ] **Step 2: Draai** de nieuwe tests. Verwacht: FAIL.
- [ ] **Step 3: Implementeer.** `judge_duplication` naar het patroon van `compare` (melding `f"{DUPLICATION_KEY}: {base} -> {now} (+{diff})\n" + locations(...)`, `MAX_LOCATIONS` als limiet). `_lower_counter` generaliseert `_lower_cognitive_counter` (laat die laatste de nieuwe aanroepen met `COMPLEXIPY_KEY`; regex `^(?P<key>{re.escape(key)})…`). `cmd_ruff`: meet via `_measure_duplication(root)` (helper die `RepeatedStringsError` omzet naar een `ratchet: …`-regel op stderr en `None`; rc 1), voeg de failures toe aan `_report_failures("the repeated-string counter rises.", …)` en de footer-lijst, de notes aan de note-uitvoer, en `repeated_strings ok (<n> repeated literals)` aan de ok-regel. `cmd_show`: `print("[duplication]")` en `repeated_strings = <total>`. `cmd_tighten`: meet, `risen.append(DUPLICATION_KEY)` bij stijging, geef `repeated_strings=` door aan `rewrite_baseline`. `BUMPABLE_FAILURE` blijft ongewijzigd (zijn regex matcht al); de test pint dat.
- [ ] **Step 4: Draai** `uv run pytest -q -n auto tests/pack/python/`. Verwacht: PASS.
- [ ] **Step 5: Commit** `feat(python): repeated_strings als ratelteller in ruff, show en tighten (#387)`.

### Task 4: Live schuldcheck in `coverage` en `nightly`

**Files:**
- Modify: `pack/python/scripts/quality/ratchet.py`
- Test: `tests/pack/python/test_ratchet.py`, `tests/pack/python/test_ratchet_nightly.py`

**Interfaces:**
- Consumes: `baseline.Exclusion` (Taak 1).
- Produces: `ratchet.IssueLookup = Callable[[int], str]`; `ratchet.lookup_issue_state(issue: int) -> str` (echte lookup: `subprocess.run(["lighthouse", "forge", "issue", "view", str(issue), "--field", "state"], capture_output=True, text=True, timeout=60, check=False)`, geeft `stdout`; exit ≠ 0, `TimeoutExpired` of `FileNotFoundError` wordt `RuntimeError(<reden>)`); `ratchet.check_exclusion_issues(exclusions: Sequence[Exclusion], lookup: IssueLookup) -> list[str]`; `cmd_coverage(..., lookup: IssueLookup = lookup_issue_state)` en `cmd_nightly(..., lookup: IssueLookup = lookup_issue_state)`.

- [ ] **Step 1: Falende tests** in `test_ratchet.py` (met fake `lookup` die aanroepen telt):
  - `test_check_open_issue_is_fine`; `test_check_closed_issue_fails` (regel bevat pad, `#644` en `closed`); `test_check_unreadable_issue_fails` (lookup gooit `RuntimeError("exit 1: not found")` → regel bevat `#644 is unreadable` en de reden); `test_check_no_exclusions_makes_no_call`.
  - Review Focus 4: lookup geeft `"open\n"` en `"OPEN"` → geen failure; `"opened"` of `""` → failure (onbekende waarde, fail closed).
  - Review Focus 5: twee uitsluitingen met issue 644 → `lookup` één keer aangeroepen; bij `closed` twee regels.
  - `test_lookup_issue_state_*` (monkeypatch `subprocess.run`): argv exact `["lighthouse", "forge", "issue", "view", "644", "--field", "state"]` met `timeout=60`; rc 1 → `RuntimeError`; `FileNotFoundError` → `RuntimeError`; `TimeoutExpired` → `RuntimeError`.
  - `test_cmd_coverage_red_on_closed_issue_before_measuring`: rc 1, de regel op stderr, `_acquire_report` niet aangeroepen.
  - `test_cmd_coverage_without_exclusions_needs_no_lookup`.
  In `test_ratchet_nightly.py`: `test_nightly_red_on_closed_debt_issue_but_still_processes_prs` (rc 1, de gesloten-regel op stderr én de per-PR rapportregel nog afgedrukt) en `test_nightly_green_with_open_debt_issue`.
- [ ] **Step 2: Draai** de nieuwe tests. Verwacht: FAIL.
- [ ] **Step 3: Implementeer** de functies in `ratchet.py` (blijft buiten `baseline.py`). Meldingen: `coverage.exclude: <path> points to #<nr>, which is closed — the debt is repaid or forgotten: remove the exclusion or open a new issue` en `coverage.exclude: <path>: #<nr> is unreadable: <reason>`. `cmd_coverage`: na `load()`, vóór `_merge_base`, print elke regel als `ratchet: <regel>` op stderr en geef 1. `cmd_nightly`: bereken `issue_failures` na `load()`, print ze meteen, laat de rest ongemoeid en eindig met `return 1 if step5_failed or floor_failures or issue_failures else 0`. `main()` hoeft niets door te geven (default `lookup`).
- [ ] **Step 4: Draai** `uv run pytest -q -n auto tests/pack/python/`. Verwacht: PASS.
- [ ] **Step 5: Commit** `feat(python): coverage en nightly eisen een open schuldissue per uitsluiting (#387)`.

### Task 5: Documentatie, changelog, dogfood en uitstroom

**Files:**
- Modify: `pack/python/skills/python-standard/claude/SKILL.md`, `pack/python/skills/python-standard/agents/SKILL.md`
- Modify: `docs/host-assumptions.md` (regelanker `ratchet.py#L854`/`baseline.py#L11` bijwerken als de `tomllib`-regel verschoof)
- Create: `changelog.d/issue-387-coverage-schuld-stringdup.md` (`type: changed`; kijk naar een bestaand fragment voor de frontmatter)
- Modify: geïnstalleerde kopieën onder `.lighthouse/` en `.claude/` (door de init, niet met de hand)

- [ ] **Step 1: Skilltekst** in beide varianten (Engels, zelfde inhoud, zoals de rest van die `SKILL.md`): het formaat `exclude = [{ path = "…", issue = N }]` met voorbeeld; de verplichte `[duplication]`-sectie; welke contexten de teller telt (vergelijking, dict-sleutel, subscript, `case`) en wat niet (docstring, f-string, logbericht, `encoding=`, toewijzing, `""`, annotatie, `Literal[...]`), en waarom (statuswaarden en sleutels zijn typo-vallen, idioom is ruis); dat de ratel met de Python van het project draait (`uv run python .lighthouse/scripts/quality/ratchet.py …`); dat `coverage` en `nightly` met een uitsluiting een forge-token nodig hebben, in GitHub Actions `GH_TOKEN: ${{ github.token }}` op de ratelstap met `permissions: issues: read`, en dat zonder token de stap rood is.
- [ ] **Step 2: Changelogfragment**: bestaande `quality-baseline.toml` met string-uitsluitingen of zonder `[duplication]` is rood tot bijgewerkt (de melding zegt hoe); een uitsluiting vraagt een forge-token in CI.
- [ ] **Step 3: `docs/host-assumptions.md`**: controleer de links met `grep -n "tomllib" pack/python/scripts/quality/*.py` en pas de regelnummers aan.
- [ ] **Step 4: Dogfood**: `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`, daarna dezelfde opdracht nog eens; verwacht `No changes.` bij de tweede.
- [ ] **Step 5: Volledige verificatie**: `uv run pytest -n auto tests/pack/python/`, `go test ./internal/packs/ ./internal/initcmd/ ./internal/packcontract/ ./internal/repopins/`, `node --test "docs/site/test/*.test.mjs"`, `lighthouse imports check`. Verwacht: alles groen.
- [ ] **Step 6: Commit** `docs(python): skilltekst, changelog en dogfood voor coverage-schuld en string-duplicatie (#387)`.
- [ ] **Step 7: Vervolgissue** voor Go (`goconst` in golangci-lint), Node en Expo via `/lighthouse-write-issue`; werk in milestone #13, "Nog niet vastgelegd", de bullet "Welk gereedschap per pack voor duplicatie, …" bij met `→ #<nr>`. Controleer eerst dat de bullet bestaat en dat een forge-token beschikbaar is; zo niet, meld in de PR dat de mutatie niet kon en laat haar over aan de gebruiker. Dit is een issue-mutatie; doe het in de uitvoerfase en meld het nummer in de PR.

## Self-review

- **Spec-dekking:** §5.1 → T1; §5.3 → T2; §5.4 → T3; §5.2 → T4; §5.5 registers → T2, fixtures → T1; §5.6 → T5; §5.7 → T5 stap 7; §6 acceptatie → tests in T1–T4. `load()` weigert een kale string in alle armen behalve `show` (leest geen baseline): geen taak nodig.
- **Consistentie:** `Exclusion`, `DUPLICATION_KEY`, `Measurement`, `measure`, `locations`, `judge_duplication`, `check_exclusion_issues`, `IssueLookup` komen overal met dezelfde naam terug.
- **Spec §7, aan de bouwer:** meldingen Engels (T4 geeft de strekking); `check_exclusion_issues` in `ratchet.py` (baseline.py blijft subprocesvrij); nightly telt `issue_failures` mee zonder vroege return; plekkenlijst gesorteerd op pad en aantal, afgekapt op `MAX_LOCATIONS`.

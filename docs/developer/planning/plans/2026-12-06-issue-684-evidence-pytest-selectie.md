# Evidence-allowlist: pytest-selectie (`-m`, `--collect-only`, `uv run --with pytest`) — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** `lighthouse evidence check` laat `uv run pytest -m <expr> --collect-only -q tests/` en `uv run --with pytest pytest …` toe, zonder dat de selectie buiten `[test_gate] evidence_test_dir` kan draaien of iets anders kan installeren.

**Architectuur:** `checkPytest` in `internal/evidence/allowlist.go` krijgt een eigen value-set `PYTEST_VAL` (`-m`), `--collect-only` in `PYTEST_FLAGS`, en een smalle uitzondering voor precies `--with pytest` tussen `run` en `pytest`. Het hergebruikt `parse`/`value` en volgt het patroon van `GIT_LOG_VAL` met een inhoudscheck op `p.vals`. De tabel in de write-pr skill is een contract (`internal/packcontract/writepr_test.go`) en gaat mee.

**Tech stack:** Go (`internal/evidence`, `internal/packcontract`), JSON-fixtures in `tests/pack/fixtures/evidence/`, skill-tekst in `pack/core/skills/write-pr/SKILL.md`.

**Spec:** geen aparte spec; het issue (#684) legt de drie toevoegingen vast. De triage (gate 4b) bevestigt dat de uitbreiding bewust is: de allowlist weigerde `-m` met opzet.

## Globale randvoorwaarden

- Alleen `-m`, `--collect-only` en `--with pytest` komen erbij; `-k`, `-p`, `-o`, `--` en elke andere uv-optie blijven geweigerd.
- Een pad onder `[test_gate] evidence_test_dir` blijft verplicht; `--collect-only` zonder pad blijft "would run the whole suite".
- `-m` blijft per commando: `grep -m` blijft geweigerd, `wc -m` blijft toegestaan, de sets lekken niet naar elkaar.
- Skilltekst en hookberichten in het Engels; artefacten (plan, changelog-fragment, commitberichten) in het Nederlands.
- Dogfood: een wijziging onder `pack/` vraagt `go run ./cmd/lighthouse init --upgrade` en een commit van de geïnstalleerde kopieën (`.claude/skills/lighthouse-write-pr/SKILL.md`, `.agents/skills/lighthouse-write-pr/SKILL.md`); CI eist `No changes.`
- Per PR een fragment in `changelog.d/`.
- Voor elke commit: `[test_gate] command` en `lighthouse imports check`. Nooit `--no-verify`.

## Review Focus

- `-m` met shell-metategens of een quote-reeks (`-m 'a; rm -x'`, `-m '$(x)'`): moet geweigerd worden, niet doorgegeven.
- `-m ""` of `-m` aan het einde: bestaande value-weigering ("lacks a value" / "empty value") moet blijven gelden.
- `-mk8s` (vastgeplakt) en `-m=k8s`: vastgeplakt toegestaan, `=`-vorm geweigerd door `value` (short value met `=`).
- `--with pytest` alleen exact: `--with x`, `--with pytest,x`, `--with=pytest`, `--with-requirements …`, `--project`, `--directory` en een tweede `--with` blijven geweigerd.
- `--collect-only` zonder pad en met pad buiten de testmap: blijft geweigerd.

## Taak 0: tokenizer (alleen verifiëren, geen code)

**Bestanden:** leest `internal/evidence/run.go` en de cel-tokenizer (zoek de aanroep van `checkPytest` op `allowlist.go:573` terug naar de plek waar een cel in args wordt gesplitst).

- [ ] **Stap 1:** Bepaal of een gequote `-m 'not slow'` in de cel als één arg bij `checkPytest` aankomt. Schrijf een tijdelijke Go-test of run `go run ./cmd/lighthouse evidence check "\`uv run pytest -m 'not slow' tests/x.py\`"` en noteer het resultaat bovenaan taak 1 in de commit-body.
- [ ] **Stap 2:** Komt `'not slow'` als twee args aan, dan moet taak 1 de `-m`-expressie als één woord (zonder spaties) toestaan; zie de charset in taak 1. Komt het als één arg aan, dan staan spaties in de charset toe.

## Taak 1: `-m <expr>` en `--collect-only`

**Bestanden:**
- Wijzig: `internal/evidence/allowlist.go` (`PYTEST_FLAGS` regel 49, nieuwe `PYTEST_VAL`, `pytestVal` bij regel 78, `checkPytest` 347-370)
- Wijzig: `tests/pack/fixtures/evidence/allowlist.json` (record `PYTEST_FLAGS` bijwerken, record `PYTEST_VAL` toevoegen)
- Wijzig: `tests/pack/fixtures/evidence/cases.json` (nieuwe gevallen)
- Wijzig: `internal/packcontract/writepr_test.go` (`allowlistRows`)
- Wijzig: `pack/core/skills/write-pr/SKILL.md:264` en de geïnstalleerde kopieën
- Maak: `changelog.d/fix-evidence-pytest-selectie.md`

**Interfaces:**
- Produceert: `Allowlist["PYTEST_VAL"] = {"-m"}`, `Allowlist["PYTEST_FLAGS"] = {"-q","-v","--collect-only"}`, en `checkPytest(args []string, testDir testDirFunc) (string, error)` met ongewijzigde signatuur.

- [ ] **Stap 1: Schrijf de falende gevallen** in `tests/pack/fixtures/evidence/cases.json`, in het formaat van de bestaande regels (`kind: "check"`):
  - toegestaan (`expect: null`): `` `uv run pytest -m k8s --collect-only -q tests/` ``, `` `uv run pytest -m "not slow and k8s" tests/unit/a.py` `` (of de variant uit taak 0), `` `uv run pytest -mk8s tests/unit/a.py` ``.
  - geweigerd: `` `uv run pytest -m 'a; rm -x' tests/unit/a.py` `` met `expect` `` `-m` expression `a; rm -x` may only contain letters, digits, `_`, spaces and parentheses ``; `` `uv run pytest -m 'a*b' tests/unit/a.py` `` met dezelfde melding voor `a*b`; `` `uv run pytest -m '$(x)' tests/unit/a.py` `` met de bestaande tokenizermelding `` `$(` (command substitution) is not allowed `` (`internal/evidence/split.go` weigert `$(` al vóór `checkPytest`, de charset-melding bereikt dit geval nooit); `` `uv run pytest -m tests/unit/a.py` `` (de `-m` slokt het pad op, dus geen pad over): `uv run pytest without a path would run the whole suite` (de no-path-controle komt dus vóór de `-m`-charsetcontrole, zie stap 3); `` `uv run pytest -m=k8s tests/unit/a.py` `` met de bestaande `=`-melding van `value`; `` `uv run pytest --collect-only` `` met `uv run pytest without a path would run the whole suite`.
  - ook toegestaan: `` `uv run pytest -q tests/` `` (het pad is de testmap zelf; zie stap 3).
  - behoud de bestaande gevallen op regel 28-33, 48-50 ongewijzigd.
- [ ] **Stap 2: Draai de test en zie hem falen.** `go test ./internal/evidence/... -run Fixtures -v` — verwacht FAIL op de nieuwe toegestane gevallen met `option `-m` (in `-m`) is not in the allowlist`.
- [ ] **Stap 3: Implementeer** in `internal/evidence/allowlist.go`:
  - `"PYTEST_FLAGS": {"-q", "-v", "--collect-only"}` en nieuw `"PYTEST_VAL": {"-m"}` (commentaar: marker-expressie, alleen letters/cijfers/`_`/spatie/haakjes); `pytestVal = setOf("PYTEST_VAL")` naast `pytestFlags`.
  - `checkPytest`: roep `parse(args[2:], pytestFlags, pytestVal, false)` aan; loop daarna over `p.vals` en weiger een waarde van `-m` die niet matcht met `^[A-Za-z0-9_ ()]+$` (pakket-niveau `regexp.MustCompile`) met exact de melding uit stap 1. Volg het patroon van de `%G`-check in de git log-checker. Volgorde in `checkPytest`: `parse`, dan de `len(p.pos) == 0`-weigering, dan pas de charsetcontrole op `p.vals` (anders geeft `-m tests/unit/a.py` de charset- in plaats van de no-path-melding). Pad-check: `pyNormpath("tests/")` is `tests` en dus geen prefix van `tests/`, waardoor de repro uit het issue (`… tests/`) nu al wordt geweigerd (`path `tests/` is not under `tests/``). Sta daarom ook een pad toe dat na `pyNormpath` gelijk is aan `pyNormpath(raw)` (`n := pyNormpath(file); n == pyNormpath(raw) || strings.HasPrefix(n, dir)`); `tests/..`, `integration/…` en `tests/../integration/x.py` blijven geweigerd.
- [ ] **Stap 4: Werk de fixtures bij.** `allowlist.json`: `PYTEST_FLAGS` krijgt `"--collect-only"`, plus een nieuw record `PYTEST_VAL: ["-m"]` (volg de sleutelvolgorde van het bestand; `internal/evidence/fixtures_test.go:111-120` vergelijkt beide kanten).
- [ ] **Stap 5: Werk de skill-tabel bij** (`pack/core/skills/write-pr/SKILL.md:264`, rij `uv run pytest`): Allowed wordt "…plus `-q`/`-v`, `--collect-only` and `-m <marker expression>` (letters, digits, `_`, spaces, parentheses)"; Not-allowed verliest `-m` en noemt `-m` met andere tekens. De letterlijke tekst "only paths under the test directory `lighthouse config test_gate.evidence_test_dir`" blijft staan en `tests/unit` komt er niet in (`writepr_test.go:239-246`). Voeg in `internal/packcontract/writepr_test.go` de regel `{"PYTEST_VAL", "| \`uv run pytest\`", ""}` aan `allowlistRows` toe.
- [ ] **Stap 6: Dogfood.** `go run ./cmd/lighthouse init --upgrade`; controleer met `git status` dat alleen de twee geïnstalleerde skillkopieën wijzigen.
- [ ] **Stap 7: Changelog-fragment** `changelog.d/fix-evidence-pytest-selectie.md`, frontmatter `type: changed`, één Engelse zin (`docs/releasing.md`: fragmenten zijn Engels): Evidence now allows `uv run pytest -m <marker> --collect-only` under the test directory.
- [ ] **Stap 8: Verifieer.** `go test ./internal/evidence/... ./internal/packcontract/...` — alles PASS. Daarna `go run ./cmd/lighthouse evidence check '`uv run pytest -m k8s --collect-only -q tests/`'` — verwacht exit 0 (kijk in `internal/cli/evidence_test.go` naar de juiste celvorm en gebruik die). Mutatiecheck: haal `--collect-only` tijdelijk uit `PYTEST_FLAGS`, zie de test falen, zet terug.
- [ ] **Stap 9: Commit**: `fix(evidence): pytest -m en --collect-only toestaan onder de testmap (#684)`.

## Taak 2: `uv run --with pytest pytest`

**Bestanden:**
- Wijzig: `internal/evidence/allowlist.go` (`checkPytest`, regels 347-351)
- Wijzig: `tests/pack/fixtures/evidence/cases.json` (regel 28 blijft, nieuwe gevallen erbij)
- Wijzig: `pack/core/skills/write-pr/SKILL.md:264` en de geïnstalleerde kopieën
- Wijzig: `changelog.d/fix-evidence-pytest-selectie.md`

**Interfaces:**
- Consumeert: `checkPytest` en `PYTEST_*` uit taak 1.
- Produceert: `checkPytest` accepteert `args` als `run pytest …` of `run --with pytest pytest …`; de rest van de keten (`parse(args[rest:], …)`, pad-check) is ongewijzigd.

- [ ] **Stap 1: Schrijf de falende gevallen** in `cases.json`:
  - toegestaan: `` `uv run --with pytest pytest -m k8s --collect-only -q tests/` ``, `` `uv run --with pytest pytest tests/unit/a.py` ``.
  - geweigerd, alle met de bestaande melding `uv: only `uv run pytest` or `uv run --with pytest pytest`, without other options between `run` and `pytest``: `--with x`, `--with pytest,x`, `--with=pytest`, `--with pytest --with x`, `--with-requirements r.txt`, `--project /tmp`, `--directory /tmp`, `--with pytest --project /tmp`; korte malformede vormen `uv run`, `uv run --with` en `uv run x` (geen panic, wel weigering).
  - werk de verwachte melding van het bestaande geval op regel 28 bij naar dezelfde nieuwe tekst.
- [ ] **Stap 2: Draai en zie falen.** `go test ./internal/evidence/... -run Fixtures -v` — FAIL op de toegestane gevallen en op de meldingtekst.
- [ ] **Stap 3: Implementeer** in `checkPytest`: bepaal `rest`: als `len(args) >= 2 && args[0] == "run" && args[1] == "pytest"` is `rest = 2`; als `len(args) >= 4 && args[0] == "run" && args[1] == "--with" && args[2] == "pytest" && args[3] == "pytest"` is `rest = 4` (de lengtecontroles zijn verplicht: geen slice `args[:4]` op een kortere `args`); anders de nieuwe weigering hierboven. De rest gaat met `args[rest:]` door dezelfde `parse` en pad-check. Geen algemene uv-optieparser.
- [ ] **Stap 4: Skill-tabel** (rij `uv run pytest`): noem `uv run --with pytest pytest` als toegestane vorm en zet "options between `run` and `pytest`" om naar "any `uv run` option other than exactly `--with pytest`". Controleer dat `TestWritePRAllowlistTableCoversTheCode` en `TestWritePRPytestDirComesFromConfig` groen blijven.
- [ ] **Stap 5: Dogfood en changelog.** `go run ./cmd/lighthouse init --upgrade`, daarna `git status`; het fragment krijgt een zin over `uv run --with pytest pytest`.
- [ ] **Stap 6: Verifieer.** `go test ./internal/evidence/... ./internal/packcontract/...` PASS; de repro uit het issue (`uv run pytest -m k8s --collect-only -q tests/`) en `uv run --with pytest pytest -m k8s --collect-only -q tests/` geven exit 0; `uv run --with x pytest tests/unit/a.py` geeft exit 1. Mutatiecheck: laat de exacte `--with pytest`-controle tijdelijk elke `--with <x>` toe en zie de weigercases falen.
- [ ] **Stap 7: Commit**: `fix(evidence): uv run --with pytest pytest toestaan (#684)`.

## Afronden

- [ ] Draai `[test_gate] command` en `lighthouse imports check` op de volledige branch; bij rood een nieuwe commit.
- [ ] Controle op wat niet bewezen wordt: de tests bewijzen de allowlist, de tabel en de kopieën; dat pytest echt alleen onder de testmap draait is een eigenschap van de padcheck, niet van dit plan.

## Zelfcontrole

- Dekking: `-m`, `--collect-only`, `--with pytest` en de repro uit het issue zitten in taak 1 en 2; de tabel- en fixture-pariteit zit in beide taken.
- Naamconsistentie: `PYTEST_VAL`/`pytestVal`, `PYTEST_FLAGS`/`pytestFlags` en `checkPytest` komen in beide taken overeen met `allowlist.go`.
- Open punt: taak 0 beslist of spaties in de `-m`-expressie kunnen; de plaats van die beslissing staat in taak 1, stap 3.

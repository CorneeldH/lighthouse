# Python-ratchet: baseline, pinbestanden en nightly

De Python-ratchet (`.lighthouse/scripts/quality/ratchet.py`) telt per as hoeveel bevindingen een repo
heeft en laat dat aantal niet stijgen: de **baseline** is het niveau van nu. Schuld mag blijven
staan, maar groeit niet. De ratchet telt zeven ruff-regels, het aantal functies boven cognitief 15
(complexipy), het aantal herhaalde string-literals en de dekking, en beoordeelt de diff-dekking per
PR.

`lighthouse init` schrijft drie projectbestanden niet: `quality-baseline.toml`, `.ruff-version` en
`.complexipy-version`. Dat zijn jouw bestanden, in de reporoot. Een vierde, `.ty-version`, is
optioneel en hoort niet bij de ratchet (zie [De pinbestanden](#de-pinbestanden)). Een repo zonder
de eerste drie gebruikt de ratchet niet: `ratchet.py` stopt met `… is missing` (de baseline) of met `… is unreadable` of
`… holds no version` (een pinbestand). Dit doc beschrijft hoe je ze schrijft en hoe je de
nightly-workflow inricht.

## De meegeleverde scripts en de linters van de repo

De scripts onder `.lighthouse/scripts/` zijn van lighthouse: `lighthouse init --upgrade` overschrijft
ze. Ze horen dus niet onder de linters van de repo. Ruff neemt per bestand de dichtstbijzijnde
config en voegt die niet samen met die van de repo; zonder eigen config zouden de scripts de regels
van de repo krijgen (bijvoorbeeld `select = ["ALL"]`), en `fix = true` zou ze herschrijven.

`init` schrijft daarom `.lighthouse/scripts/ruff.toml` mee, een bestand van lighthouse zoals de
scripts zelf (`uninstall` haalt het weer weg). Het doet drie dingen:

- `exclude = ["*.py"]` met `force-exclude = true`: `ruff check .` en `ruff format .` slaan de scripts
  over.
- `line-length = 100`: een tool die een script bij naam krijgt (pre-commit, een editor) formatteert
  het niet anders dan lighthouse het schrijft.
- `[lint] select = []`: ook zo geen enkele regel.

De ruff-config van de repo hoeft niet te veranderen. Pas `.lighthouse/scripts/ruff.toml` niet aan: de
volgende `init --upgrade` zet het terug.

`ty` pakt de scripts wel op bij `ty check .` en vindt er niets in. De `ty-gate` van lighthouse
controleert alleen de mappen in `python.source_dirs`; staat `.lighthouse` daar niet in, dan komen de
scripts niet in beeld. Een andere linter of type-checker (mypy, pre-commit-hooks met eigen
`files`-filter) leest `ruff.toml` niet: sluit `.lighthouse/` daar zelf uit.

## De baseline

`quality-baseline.toml` heeft vier verplichte secties. Een sectie die ontbreekt, een onbekende sectie
of een onbekende sleutel is een fout: het bestand wordt strikt gelezen, zodat een typefout geen regel
stilletjes uitschakelt. Alle waarden zijn gehele getallen; `true` of een kommagetal is een fout.

| Sectie | Sleutels | Eis |
|---|---|---|
| `[ruff]` | `C901`, `TRY400`, `F401`, `F841`, `S110`, `S112`, `PT011` | precies deze zeven, elk een geheel getal ≥ 0 |
| `[coverage]` | `min_diff_pct`, `min_total_pct` | geheel getal 0..100 |
| `[coverage]` | `exclude` (optioneel) | lijst van `{ path = "…", issue = 123 }` |
| `[complexipy]` | `cognitive_over_15` | geheel getal ≥ 0 |
| `[duplication]` | `repeated_strings` | geheel getal ≥ 0 |

De regels in `[ruff]` zijn tellers: het aantal bevindingen van die regel mag niet stijgen. De acht
regels die op nul horen te staan (`E722`, `B006`, `F403`, `F811`, `B023`, `PT012`, `PGH003`,
`PGH004`) horen er niet in; een van die namen in `[ruff]` is een fout, want nul is een grens en geen
niveau.

`min_diff_pct` is het beleid per PR: het minimale dekkingspercentage van de gewijzigde regels.
`min_total_pct` is de gemeten totale dekking als ondergrens; die groeit mee zodra nieuwe code de
dekking verhoogt.

Een uitsluiting in `exclude` noemt het pad en het schuldissue dat ervan is: `path` moet bestaan (een
uitsluiting die niets raakt, doet stilletjes niets) en `issue` is een geheel getal groter dan 0 dat naar een open issue wijst: `coverage` en `nightly`
controleren dat live en zijn rood zodra het issue dicht is. Een
kale string als uitsluiting is een fout.

Een volledig bestand:

```toml
[ruff]
C901   = 12
TRY400 = 3
F401   = 0
F841   = 1
S110   = 2
S112   = 0
PT011  = 4

[coverage]
min_diff_pct  = 90
min_total_pct = 78
exclude = [
  { path = "src/legacy/importer.py", issue = 123 },
]

[complexipy]
cognitive_over_15 = 5

[duplication]
repeated_strings = 14
```

## De pinbestanden

De ratchet meet met een vaste versie van ruff en van complexipy, zodat een nieuwe release de cijfers
niet verschuift op een PR die niets wijzigde. De versies staan elk in een eigen bestand in de reporoot:

- `.ruff-version`
- `.complexipy-version`

Elk bestand bevat één kale versie `X.Y.Z` (bijvoorbeeld `0.8.4`), niets anders. Een bestand dat
ontbreekt of iets anders bevat, laat `ratchet.py` stoppen.

Daarnaast kan een repo `.ty-version` schrijven, met dezelfde vorm (`X.Y.Z`). Dat bestand is optioneel
en staat los van de ratchet: de ty-gate en de KPI-rij van `lighthouse-python-standard` draaien die
versie van ty. Zonder bestand geldt de pack-pin 0.0.72; een bestand met andere inhoud laat de
ty-gate stoppen met `COULD NOT CHECK`.

## Een eerste baseline maken

1. Schrijf `.ruff-version` en `.complexipy-version` met de versies die je wilt vastpinnen.
2. Meet het niveau van nu:

   ```
   uv run python .lighthouse/scripts/quality/ratchet.py show
   ```

   De uitvoer is de secties `[ruff]`, `[complexipy]` en `[duplication]`, plus commentaarregels voor de
   zero-regels (die moeten 0 zijn; zie hierboven).
3. Plak die uitvoer als `quality-baseline.toml`. `show` schrijft `[coverage]` niet: voeg die sectie
   zelf toe met startwaarden, bijvoorbeeld `min_diff_pct = 90` en `min_total_pct = 0`.
   `ratchet.py tighten` zet `min_total_pct` later op het gemeten niveau.
4. Bevestig dat het groen is:

   ```
   uv run python .lighthouse/scripts/quality/ratchet.py ruff
   ```

5. Verlaag de baseline zodra het aantal bevindingen daalt:

   ```
   uv run python .lighthouse/scripts/quality/ratchet.py tighten
   ```

   `tighten` schrijft het bestand: de tellers gaan omlaag en `min_total_pct` omhoog, nooit andersom.
   Het draait de suite met dekking als er geen `coverage.json` ligt. Is de gate rood, dan raakt
   `tighten` het bestand niet aan: herstel eerst, verlaag daarna. De PR rond de wijziging maak je zelf;
   zo blijft de verlaging zichtbaar in een diff.

## De nightly-workflow

`ratchet.py nightly` beoordeelt de diff-dekking van elke PR die sinds het watermerk is gemerged, op
één dekkingsrapport van de volledige suite. Per PR onder de drempel maakt of werkt het een issue bij,
zet het een handoff-comment en zet het issue, alleen met `[forge.board]`, op het board. Het
nightly-oordeel is ook rood zonder falende PR: het controleert `min_total_pct` op hetzelfde rapport en
de open-staat van de `exclude`-issues. Het rapport moet hetzelfde bereik dekken
als `tighten` en `coverage`: het wordt gemeten zoals `coverage_argv` dat doet, met
`python.coverage_command` en een `--cov=<dir>` per map in `python.source_dirs`, en
`--cov-report=json:coverage.json`. Een kale `--cov` dekt iets anders.

Een volledig voorbeeld, `.github/workflows/nightly.yml` (pas `--cov=src` aan op `python.source_dirs`
en `uv run pytest` op `python.coverage_command`):

```yaml
name: Nightly

on:
  schedule:
    - cron: '17 2 * * *'
  workflow_dispatch:

permissions:
  contents: read

jobs:
  nightly:
    runs-on: ubuntu-latest
    timeout-minutes: 30
    permissions:
      contents: read
      issues: write
      actions: read
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          fetch-depth: 0
          persist-credentials: false

      - uses: astral-sh/setup-uv@36300bab3f61b84e19f32b6bd26b7897f3c7e951 # v10.4.2

      - run: uv sync --locked

      # Which lighthouse this project runs: the first `version =` of the manifest.
      - name: Which lighthouse
        id: lighthouse
        run: |
          version=$(sed -n 's/^version = "v*\([^"]*\)"$/\1/p' .lighthouse/manifest.toml | head -n 1)
          if [ "$version" = dev ] && [ -f cmd/lighthouse/main.go ]; then
            echo "build=true" >> "$GITHUB_OUTPUT"
          else
            echo "build=false" >> "$GITHUB_OUTPUT"
          fi

      - name: Set up Go
        if: steps.lighthouse.outputs.build == 'true'
        uses: actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0
        with:
          go-version-file: go.mod

      - name: Get lighthouse
        env:
          GH_TOKEN: ${{ github.token }}
        run: |
          set -euo pipefail
          version=$(sed -n 's/^version = "v*\([^"]*\)"$/\1/p' .lighthouse/manifest.toml | head -n 1 || true)
          if [ -z "$version" ]; then
            echo "::error::no version = line in .lighthouse/manifest.toml"
            exit 1
          fi
          mkdir -p "$RUNNER_TEMP/bin"
          if [ "$version" = dev ]; then
            if [ ! -f cmd/lighthouse/main.go ]; then
              echo "::error::.lighthouse/manifest.toml says version = \"dev\", but this checkout has no cmd/lighthouse to build"
              exit 1
            fi
            go build -o "$RUNNER_TEMP/bin/lighthouse" ./cmd/lighthouse
          else
            case "$RUNNER_OS" in
              Linux) os=linux ;;
              macOS) os=darwin ;;
              *) echo "::error::no lighthouse binary for runner OS $RUNNER_OS"; exit 1 ;;
            esac
            case "$RUNNER_ARCH" in
              X64) arch=amd64 ;;
              ARM64) arch=arm64 ;;
              *) echo "::error::no lighthouse binary for runner architecture $RUNNER_ARCH"; exit 1 ;;
            esac
            gh release download "v$version" \
              --repo CorneeldH/lighthouse \
              --pattern "lighthouse_${os}_${arch}" --pattern SHA256SUMS \
              --dir "$RUNNER_TEMP/bin"
            (
              cd "$RUNNER_TEMP/bin"
              if command -v sha256sum >/dev/null; then
                sha256sum --check --ignore-missing SHA256SUMS
              else
                shasum -a 256 -c --ignore-missing SHA256SUMS
              fi
            )
            mv "$RUNNER_TEMP/bin/lighthouse_${os}_${arch}" "$RUNNER_TEMP/bin/lighthouse"
            chmod +x "$RUNNER_TEMP/bin/lighthouse"
          fi
          echo "$RUNNER_TEMP/bin" >> "$GITHUB_PATH"

      - name: Measure coverage
        run: uv run pytest --cov=src --cov-report=json:coverage.json

      - name: Judge the merged PRs
        env:
          GH_TOKEN: ${{ github.token }}
        run: uv run python .lighthouse/scripts/quality/ratchet.py nightly --report coverage.json
```

De job-`permissions` zijn nodig: de nightly maakt en wijzigt issues (`issues: write`) en leest de runs
voor het watermerk (`actions: read`).

### Het watermerk

Zet in `lighthouse.toml`:

```toml
[python]
nightly_workflow = "nightly.yml"
```

De waarde is de bestandsnaam van de workflow. Het watermerk is de commit van de laatste geslaagde run
van die workflow met event `schedule` op de default branch. Een handmatige `workflow_dispatch`-run
telt niet mee: anders zou een handmatige run met een lage drempel het watermerk verschuiven en
zouden de PR's ertussen nooit beoordeeld worden. Zonder de sleutel, of zonder geslaagde run, oordeelt
de nightly de merges van de laatste 24 uur en zegt dat op stderr.

### Opties en omgeving

- `--report <pad>` is verplicht: het `coverage.json` van de volledige suite.
- `--since <sha>` neemt een eigen watermerk in plaats van de laatste geslaagde nightly.
- `--min-diff-pct <n>` overschrijft de drempel (standaard `min_diff_pct` uit de baseline).
- `--dry-run` meldt alleen wat er zou gebeuren, zonder `gh`-mutaties.
- `LIGHTHOUSE_BOARD_TOKEN`: verplicht zodra `[forge.board]` in `lighthouse.toml` staat. Zonder is de
  stap rood bij een gevallen PR; het issue en de handoff zijn dan wel gemaakt, alleen de boardstap
  ontbreekt. Het token moet naar het board mogen schrijven. Zonder `[forge.board]` is er geen
  boardstap en geen token nodig.
- `LIGHTHOUSE_HANDOFF_WORKTREE`: het pad dat de handoff noemt. Zonder wijst de handoff naar de
  hoofdcheckout zoals die op de runner staat, een runnerpad dat voor niemand bruikbaar is; zet het
  op het pad op de machine waar het werk wordt opgepakt.

## Migreren

Een baseline van vóór deze eisen is rood tot hij is bijgewerkt:

- Een `exclude` met kale strings (`exclude = ["src/legacy"]`) schrijf je om naar
  `{ path = "src/legacy", issue = <nr> }`, met het schuldissue dat de uitsluiting bezit.
- Een baseline zonder `[duplication]` krijgt die sectie: `ratchet.py show` print de waarde voor
  `repeated_strings`.

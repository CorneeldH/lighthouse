# Screenshot als bewijs voor een UI-criterium

Een acceptatiecriterium over wat een gebruiker ziet, bewijs je niet met de uitvoer van een
commando. Daarom mag zo'n criterium een UI-rij in de Evidence-tabel van een PR krijgen: een
UI-testcommando in *Command* en een screenshot als link in *Result* (#621). Het screenshot komt
uit een commando, dus de check is te herhalen; een los geplakt plaatje telt niet.

## Aanzetten

Alles is opt-in, in de tabel `[evidence]` van `lighthouse.toml` (`internal/config`):

| Sleutel | Betekenis |
|---|---|
| `evidence.ui_command` | het UI-testcommando, bijvoorbeeld `npx playwright test` |
| `evidence.ui_test_dir` | de map waaronder de paden in de Command-cel vallen; verplicht naast `ui_command` |
| `evidence.ui_setup` | optioneel: opdrachten die de UI-run voorbereiden |

Zonder `evidence.ui_command` is er geen UI-rij en merkt een repo hier niets van. Een rij die de
ingebouwde vormen van de allowlist al toestaan, leest de config niet.

## De rij

De Command-cel roept `ui_command` aan met alleen paden onder `ui_test_dir`
(`internal/evidence/ui.go`). De Result-cel eindigt op ` · ![alt](url)`; `internal/prbody`
(`image.go`) controleert dat afbeeldingsdeel en de linkvorm in `pr-create-gate`. De link pint
de commit:

- GitHub: `https://github.com/<owner>/<repo>/blob/<sha>/<path>?raw=true`
- GitLab: `https://<host>/<project>/-/raw/<sha>/<path>`

## Publiceren

`lighthouse evidence publish <png> --issue <nr> --command '<cel>'` (`internal/evidence/publish.go`)
draait de UI-test van de Command-cel zelf. Het publiceert de PNG alleen bij exit 0, als die
tijdens de run is geschreven en er geen tweede verse PNG naast staat. De commit komt op de orphan
branch `lighthouse-evidence` op origin, als `<issue>/<id>-<naam>`, met `Evidence-Command: <cel>`
als laatste regel. Werkboom en huidige branch blijven onaangeroerd. De link verschijnt pas als de
commit op origin staat. `write-pr` zet alleen een link uit dit commando in *Result*.

`lighthouse worktree-audit` beschermt de branch `lighthouse-evidence` altijd, ook zonder
`[worktree_audit]`-configuratie (`internal/worktreeaudit/judge.go`).

## Herkomst controleren

`lighthouse evidence run` knipt het afbeeldingsdeel van *Result* af en controleert de herkomst
(`internal/evidence/provenance.go`): de commit staat op `origin/lighthouse-evidence`, voegt het
pad zelf toe of wijzigt het, en zijn `Evidence-Command`-trailer is argv-gelijk aan de
Command-cel. Lukt de fetch niet, of ontbreekt `forge.repo`, dan is de rij niet meetbaar.

Zonder `--before-pr` draait `ui_setup` eenmaal vóór de eerste UI-rij, elk commando met een
deadline van 900 s. Ontbreekt of faalt de setup, dan zijn de UI-rijen niet meetbaar, nooit
"klopt niet". `close-issue` behandelt een plaatje zonder deze herkomst als geen bewijs.

## In deze repo

Lighthouse zet `[evidence]` zelf aan, met de Playwright-tests onder `web/e2e` (#1015). Elke
bewijsrij draait vanuit de root van de werkboom; `npm --prefix web` draait het e2e-script in
`web/`, dus `LIGHTHOUSE_BIN` staat relatief aan die map. `ui_setup` installeert de pakketten,
bouwt de SPA en de binary `lighthouse` in de root (gitignored) en installeert Chromium. Een UI-rij
noemt één testbestand:

```text
env LIGHTHOUSE_BIN=../lighthouse npm --prefix web run e2e -- web/e2e/<naam>.e2e.ts
```

Die test schrijft tijdens de run één PNG, en die geeft je aan `lighthouse evidence publish`.

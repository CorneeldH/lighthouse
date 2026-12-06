# Secret-scan bij push naar `pack/core` (#618)

Datum: 2026-12-06. Status: ontwerp, ter goedkeuring.

## Aanleiding

Lighthouse scant elke push met gitleaks: het commitbereik dat de remote nog niet heeft, en de
Entire-checkpoints onder `refs/entire/*` per blob ([secret-scan.md](../../../secret-scan.md),
#194, #198). Die scan zit in `tools/hooks/pre-push-secret-scan.sh` en wordt geplaatst door
`tools/hooks/install.sh`. Daarmee bestaat hij alleen in deze repo. Paia scant alleen de tip en de
checkpoints nog niet; het moet de scan van lighthouse afnemen in plaats van een eigen versie te
bouwen.

Milestone 19 (*Veiligheidspoorten*) vraagt: "De secret scan over commitbereik en checkpoints is
onderdeel van `pack/core`; lighthouse gebruikt de pack-versie in plaats van `tools/hooks/`."

## Hoe het nu werkt

- **Half shell, half Go.** De checkpoint-scan, de begrenzing en de entire-regels zitten al in Go
  (`lighthouse checkpoint-scan scan|push|entire-remote|remote-exclusion|run-bounded`,
  `internal/checkpointscan`, `internal/cli/checkpoint_scan.go`). De ref-routing, de bereikscan
  (`gitleaks git --log-opts`), de foutmeldingen en de gitleaks-check staan in het shellscript.
- **Het script zoekt zichzelf.** Het blok in `.git/hooks/pre-push` zoekt het script in de pushende
  checkout of in de hoofdcheckout, en het script leest `.gitleaks.toml` relatief aan zijn eigen pad.
  In een andere repo bestaat dat pad niet.
- **`init` schrijft vandaag geen git-hook.** `.git/hooks` is niet getrackt en gedeeld door alle
  worktrees; `entire enable --force` en `entire configure --force` herschrijven `pre-push` en laten
  het blok vallen.
- **De gitleaks-pin staat alleen in CI** (`.github/workflows/ci.yml`: `VERSION: 8.30.1` plus
  sha256). De hook kijkt alleen of `gitleaks` op `PATH` staat.
- **Afwijking van de AC.** Zonder gitleaks mag een push naar een remote die een lokaal pad is nu
  ongescand door. De AC zegt: zonder gitleaks blokkeert de push met `COULD NOT CHECK`.

## Doel

Elke repo met lighthouse op stand `standard` of `strict` scant elke push op geheimen, over het
commitbereik en, als de repo checkpoints heeft, over `refs/entire/*`. Hetzelfde gedrag als nu in
lighthouse, uit één binary, zonder bestand in de repo dat de hook moet vinden.

Succes: paia draait `lighthouse init --upgrade` en scant daarna elke push zoals lighthouse;
`tools/hooks/` bestaat niet meer.

## Niet-doelen

- De logica van `internal/checkpointscan` zelf (blobscan, ledger, begrenzing, `held.txt`,
  bulkvolume). Die verhuist niet en verandert niet van gedrag.
- Een eigen download van gitleaks door lighthouse (zie *Benaderingen*, pin b). Mogelijk een
  later issue.
- Gitleaks in de gedeelde devcontainer, de kenn-forge-workspaces en op de host van de
  checkpoint-push-timer: #668. Zonder de gepinde gitleaks stopt elke geautomatiseerde push daar
  met `COULD NOT CHECK`; dat is bedoeld. #668 moet klaar zijn vóór de upgrade in die omgevingen.
- Een gitleaks-workflow in `pack/core/workflows/` voor de CI van elke repo: #669. Nu draait
  alleen de `ci.yml` van lighthouse gitleaks.
- Bevindingen in een gebruikersrepo wegwerken (no-go van de milestone).
- Dependency-scanners; dat is het andere spoor van milestone 19.

## Anti-doelen

- Een push die ongescand vertrekt terwijl de stand `on` is. Elke situatie waarin de scan niet kan
  draaien, eindigt in een blokkade met `COULD NOT CHECK`, nooit in een stille doorgang.
- Een hookblok dat wijst naar een bestand dat kan verdwijnen.
- Een `light`-repo die zonder het te weten gitleaks moet installeren.

## Benaderingen

### Vorm van de scan — gekozen: a

- **a) Alles in Go, dun blok in de hook (gekozen).** Eén subcommando doet wat het shellscript nu
  doet. Het blok in `.git/hooks/pre-push` roept alleen dat commando aan. Zoeken naar een script
  vervalt, de pin zit in de binary, paia heeft alleen de binary nodig. Kost: ongeveer 240 regels
  shell herschrijven, en de e2e-tests mee.
- b) Het shellscript naar `pack/core`, door `init` gekopieerd. Minder werk, maar pin en
  entire-logica blijven in shell, en de kopie loopt per repo achter.
- c) Gemengd zoals nu. Twee plekken voor één gate.

Gekozen omdat het blok dan niet meer naar een bestand kan wijzen dat er niet is, en de scan, de
pin en de begrenzing op één plek staan.

### Installatie — gekozen: a

- **a) `init` schrijft een idempotent blok bovenaan `.git/hooks/pre-push` (gekozen),** boven de
  regel van entire, zoals `install.sh` nu doet. `level-check` waarschuwt bij SessionStart als het
  blok ontbreekt. Kost: een clone zonder `init` heeft geen scan tot `init` draait; de agent ziet
  dat meteen.
- b) `core.hooksPath` naar een getrackte map. Valt af: `core.hooksPath` is lokale config en zit
  dus ook niet in een clone, en entire schrijft zijn hook in `.git/hooks`, die dan niet meer telt.
- c) Een hookmanager (lefthook, pre-commit). Valt af: een extra afhankelijkheid per repo, en hij
  botst met hoe entire `pre-push` beheert.

### Gitleaks-pin — gekozen: a

- **a) Exacte versie in de binary (gekozen).** Lighthouse kent één gitleaks-versie. De scan
  vergelijkt die met `gitleaks version`; een andere versie is `COULD NOT CHECK` met de
  installatie-instructie. CI leest dezelfde pin. Kost: wie een nieuwere gitleaks heeft, wacht op
  een ophoging van de pin.
- b) Lighthouse haalt de gepinde release zelf op en controleert de sha256. De enige vorm waarin de
  checksum iets bewijst, maar meer code en netwerk bij de eerste push. Mogelijk later.
- c) Minimumversie. Geen pin: een nieuwere gitleaks met andere regels scant dan stil anders dan CI.

## Ontwerp

### 1. Subcommando

`lighthouse secret-scan pre-push <remote> <url>`, met de ref-regels van git op stdin, precies de
interface van een `pre-push`-hook. Exitcodes: 0 doorgaan, 10 geblokkeerd (vondst, entire-regel of
`COULD NOT CHECK`). Elke andere waarde (ook de 1 van cobra bij `unknown command`) leest het blok
als een binary die het subcommando niet kent (zie 3). *(eigen keuze na spec-review, r1-f3)* Het neemt alles over wat `pre-push-secret-scan.sh` nu doet, in dezelfde
volgorde en met dezelfde meldingen:

1. Toplevel bepalen; zonder werkboom `COULD NOT CHECK`.
2. Entire-instellingen lezen (de logica achter `checkpoint-scan entire-remote`, nu direct
   aangeroepen). Mag entire zelf pushen: blokkeren met de bestaande uitleg.
3. Ref-regels lezen. Verwijderingen overslaan. Een entire-ref (`refs/entire/*`,
   `refs/heads/entire/*`, aan beide kanten van de regel) naar een remote die niet de
   checkpoint-remote is: blokkeren. `refs/entire/*` gaat naar de blobscan, de rest naar de
   bereikscan, met `^<remote sha>` als die lokaal bestaat.
4. Niets te sturen: exit 0, zonder gitleaks-check.
5. Gitleaks-check: niet op `PATH` of een andere versie dan de pin: `COULD NOT CHECK`, met de
   gepinde versie en de installatie-URL. De uitvoer van `gitleaks version` wordt vergeleken na
   het weghalen van witruimte en een voorloop-`v`; elke installatiewijze die de gepinde versie
   print is goed. *(eigen keuze na spec-review, r1-f6)* **Geen uitzondering meer voor een lokaal pad** (AC).
6. Checkpoints: de blobscan van `internal/checkpointscan`, begrensd, met de ledger.
7. Bereik: één begrensde `gitleaks git <toplevel> --log-opts=<tips> <excludes> [--not
   <remote-exclusion>]`, zoals nu.
8. Fout- en vondstmeldingen gelijk aan nu (rc 1: vondst; anders: scan niet voltooid; de eigen
   weigering van het bulkvolume ongewijzigd doorgeven).

De bestaande `checkpoint-scan`-subcommando's blijven bestaan: `checkpoint-scan push` en het
handwerk in [secret-scan.md](../../../secret-scan.md) gebruiken ze.

**Config.** `.gitleaks.toml` uit de toplevel van de pushende checkout, voor de bereikscan en de
blobscan. `init` zaait er een als hij ontbreekt (zie 3a). Het blok staat echter in de gedeelde
common git-dir en geldt dus direct voor elke worktree, terwijl het gezaaide bestand pas op de
default branch komt na de merge van de upgrade-PR. Ontbreekt de config in de toplevel, dan schrijft
het subcommando dezelfde inhoud als wat `init` zaait (`[extend] useDefault = true`) naar een
tijdelijk bestand en geeft dat pad aan `internal/checkpointscan` en gitleaks, zodat dat pakket
ongewijzigd blijft (ledger en blobscan eisen een configpad). Een push is dus nooit geblokkeerd
alleen omdat het bestand nog niet in de checkout staat. *(mijn keuze; aangepast na spec-review, r1-f4)*

### 2. De pin

Eén bron voor de gitleaks-versie in de Go-code, bijvoorbeeld een constante in
`internal/checkpointscan` of in een bestaand pins-pakket. `ci.yml` houdt zijn `VERSION` en sha256;
een test (naast `internal/repopins/workflows_test.go`) faalt als `VERSION` in `ci.yml` afwijkt van
de constante. Ophogen is één PR die beide wijzigt.

### 3. Het hookblok

`init` (en `init --upgrade`) zet bovenaan `.git/hooks/pre-push` van de common git-dir een blok
tussen vaste markers, met een shebang `#!/bin/sh` als het bestand nieuw is. Het blok is POSIX sh
en doet alleen dit:

- de ref-regels van stdin bewaren (de rest van de hook, de regel van entire, heeft ze ook nodig);
- `lighthouse secret-scan pre-push "$@"` draaien met die regels, met de binary gezocht zoals
  `pack/core/hooks/run.sh` dat doet: eerst `.lighthouse/bin/lighthouse` van de checkout (de
  dev-checkout van lighthouse bouwt die zelf), dan `PATH`. *(mijn keuze)*
- bij exit 10 stoppen met exit 1 (het subcommando heeft zijn melding al gegeven); bij een andere
  exit ongelijk aan 0 (een binary zonder `secret-scan`, bv. `unknown command`) en zonder binary:
  `COULD NOT CHECK` met de remedie (`git merge origin/<default>` en opnieuw bouwen, of
  `lighthouse self-update`) en stoppen *(eigen keuze na spec-review, r1-f3)*;
- daarna stdin terugzetten voor de rest van de hook.

Idempotent: een tweede run verandert niets; een oud blok (ook het blok van `tools/hooks/install.sh`,
met zijn eigen markers) wordt vervangen. De code voor het weghalen en invoegen komt uit
`install.sh` (de awk-strip), nu in Go, in de stijl van `internal/initcmd/gitattributes.go`.

**Uitrol over worktrees.** Het blok staat in de common git-dir, de binary is per worktree. Zodra de
dogfood-upgrade in één worktree van lighthouse draait, roept de gedeelde hook in elke andere
worktree `lighthouse secret-scan pre-push` aan. Een branch van vóór deze wijziging heeft die
binary nog niet (`.lighthouse/bin` en de release op `PATH` kennen het commando niet): die push
eindigt in `COULD NOT CHECK` met de remedie hierboven, tot die branch main heeft gemerged en
opnieuw gebouwd is. Dat is bedoeld en blijft zo; het is geen stille doorgang.
*(eigen keuze na spec-review, r1-f3)*

**Verhouding tot het plan van `init`.** Het blok is geen bestand in het `init`-plan (niet getrackt,
dus geen diff en geen `No changes.`-regel). `init` stemt het blok af nadat het plan is afgehandeld:
na een bevestigde apply, en ook als het plan leeg is (`No changes.`). Weigert de gebruiker, of
draait hij niet-interactief zonder bevestiging, dan schrijft `init` het blok niet. Zijn melding
(`secret-scan block installed|removed|unchanged`) gaat naar stderr, nooit naar stdout, zodat de
dogfood-stap van CI (`test "$out" = "No changes."`, stdin leeg) groen blijft.
*(eigen keuze na spec-review, r1-f2)*

`init` raakt `.git/hooks` alleen aan in een git-repo met een common git-dir; elders meldt het één
regel en gaat door. `uninstall` haalt het blok weg en laat de rest van `pre-push` staan.

**`core.hooksPath` gezet** (husky, lefthook, pre-commit): git leest `.git/hooks/pre-push` dan niet.
`init` schrijft geen blok, ook niet in de hooksPath-map (die is vaak getrackt), en meldt
`COULD NOT CHECK — core.hooksPath is set; the secret scan is not installed`. `level-check` meldt
hetzelfde. Een blok in `.git/hooks` dat git niet leest, telt nooit als geïnstalleerd. *(mijn keuze)*

### 3a. `.gitleaks.toml` zaaien

Heeft de repo geen `.gitleaks.toml` en staat `secret-scan` op `on`, dan schrijft `init` er een met
alleen `[extend] useDefault = true` en een commentaarregel die naar
[secret-scan.md](../../../secret-scan.md) wijst. Een bestaande wordt nooit aangeraakt. Dit volgt
het patroon van het zaaien van `dependabot.yml` (`internal/initcmd/dependabot.go`). *(mijn keuze)*

### 4. Component en stand

Een nieuw component `secret-scan` in `pack/core/levels.toml`: **uit op `light`, aan op `standard`
en `strict`**. Hij komt **niet** in `pack/core/hooks/blocking`: dat is de lijst van Claude-hooks
van `run.sh`, en de lijsttests in `internal/canary` eisen daar Claude-payloads. De canaries zijn
e2e-tests (zie 6). *(mijn keuze)*

Het component heeft een unit nodig: `TestLevelsNameOnlyRealComponents`
(`internal/packs/component_test.go`) is rood voor een naam in `levels.toml` waar geen unit bij
hoort, en componenten komen alleen uit units (`packs.Component`). Het blok zelf staat niet in een
packbestand. De bouwer geeft het component een unit: bij voorkeur een packbestand dat het blok als
sjabloon draagt en via `[owners]` aan `secret-scan` hangt; of een bewuste, in de test genoemde
uitzondering voor een component zonder unit. Beide houden de test groen. *(eigen keuze na
spec-review, r1-f1)*

- Stand `on`: `init` zet het blok.
- Stand `off`: `init` haalt een blok van een eerdere run weg.
- Een stand `log` heeft geen betekenis voor een git-hook; die bestaat voor dit component niet.
  *(mijn keuze)*

### 5. Waarschuwing als het blok ontbreekt

`level-check` (SessionStart, blokkeert nooit) meldt één regel als de stand van `secret-scan` `on`
is en `.git/hooks/pre-push` het blok niet bevat, met de remedie `lighthouse init --upgrade`.
Een lijst `components.toml` van vóór dit component telt `secret-scan` als `on` (een niet genoemd
component is aan, `internal/levels/installed.go`): tussen de binary-upgrade en `init --upgrade`
geeft de waarschuwing dus ruis, met de juiste remedie. *(eigen keuze na spec-review, r1-f5)* Kan
het de hook niet lezen, dan zegt het `COULD NOT CHECK`. Dit vangt `entire enable --force`, een
verse clone en een tweede machine.

### 6. Canaries

Elke blokkerende regel heeft een canary die bewijst dat hij vangt:

| Regel | Canary |
|---|---|
| geheim in een commit van het bereik | push van een commit met een nep-token: geblokkeerd |
| geheim in een eerder commit, verwijderd in de tip | idem, geblokkeerd |
| geheim in een checkpoint-blob | push van `refs/entire/...` naar de checkpoint-remote: geblokkeerd |
| entire mag zelf pushen | `push_sessions` niet `false`: geblokkeerd |
| entire-ref naar een andere remote | geblokkeerd |
| gitleaks ontbreekt | `COULD NOT CHECK`, ook naar een lokaal pad |
| gitleaks van een andere versie | `COULD NOT CHECK` |
| `lighthouse` ontbreekt in het blok | `COULD NOT CHECK` |

De canaries zijn e2e-tests die het door `init` geïnstalleerde blok echt laten pushen, naar een
lokale bare remote. Ze draaien in CI met `LIGHTHOUSE_REQUIRE_GITLEAKS=1`, en een weggehaalde regel
maakt er een rood. Zonder die variabele slaan ze over als gitleaks ontbreekt of een andere versie
dan de pin heeft (zoals nu bij een ontbrekende gitleaks); met de variabele is dat rood.
*(eigen keuze na spec-review, r1-f7)*

### 7. Lighthouse zelf

- `tools/hooks/pre-push-secret-scan.sh` en `tools/hooks/install.sh` verdwijnen.
- `e2e/prepushscan_test.go` test het geïnstalleerde blok plus het subcommando, met dezelfde
  gevallen als nu (inclusief de allowlist-tests van `.gitleaks.toml`). Het geval "zonder
  `tools/hooks/`" wordt "zonder `lighthouse` op `PATH`".
- `ci.yml`: de selectors (`./internal/checkpointscan/... ./internal/cli/` en
  `-run 'TestPrePushScan|TestSecretScan'`) en het commentaar die `tools/hooks` noemen, volgen; een
  subcommando in een nieuw pakket en de canaries krijgen namen en pakketten die die selectors
  vangen, anders slaan ze in de enige job met gitleaks stil over. `docs/levels.md` krijgt de rij
  van `secret-scan` in de standtabel. *(eigen keuze na spec-review, r1-f7)*; het aantal
  gate-stappen in `internal/repopins/workflows_test.go` volgt als dat verandert.
- Dogfood: `go run ./cmd/lighthouse init --upgrade` en het geïnstalleerde resultaat committen; CI
  eist `No changes.`. Het blok in `.git/hooks` is niet getrackt en valt daarbuiten.
- `docs/secret-scan.md` beschrijft de pack-versie: het subcommando, het blok, de stand, de pin en
  de waarschuwing van `level-check`, in plaats van `tools/hooks/`.
- Een fragment in `changelog.d/`.

## Beslissingen

Van de gebruiker:

- Vorm a: alles in Go, dun blok.
- Installatie a: blok bovenaan `.git/hooks/pre-push`, waarschuwing via `level-check`.
- Stand: uit op `light`, aan op `standard` en `strict`.
- Pin a: exacte versie in de binary, gedeeld met CI.
- Geautomatiseerde pushes zonder de gepinde gitleaks blokkeren; de voorziening is #668.
- Een CI-workflow voor andere repo's valt buiten deze issue: #669.

Mijn keuzes, ter controle:

- Geen uitzondering meer voor een remote die een lokaal pad is (volgt uit de AC).
- `init` zaait `.gitleaks.toml` met `[extend] useDefault = true` als hij ontbreekt; ontbreekt hij
  toch in de toplevel, dan gebruikt de scan diezelfde inhoud via een tijdelijk bestand.
- `core.hooksPath` gezet: geen blok, `COULD NOT CHECK` in `init` en `level-check`.
- Het blok zoekt de binary zoals `run.sh`: eerst `.lighthouse/bin/lighthouse`, dan `PATH`.
- Geen vermelding in `pack/core/hooks/blocking`; de canaries zijn e2e-tests.
- Naam van het subcommando: `lighthouse secret-scan pre-push`; naam van het component:
  `secret-scan`.
- Geen stand `log` voor dit component.

## Aan de bouwer

- Waar de pin-constante woont.
- De pakketindeling van het subcommando (nieuw pakket of bij `internal/checkpointscan`).
- De exacte markers van het blok, zolang het oude blok van `install.sh` herkend en vervangen wordt.

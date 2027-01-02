# Scan op kwetsbare dependencies

Elke repo met lighthouse op stand `standard` of `strict` scant elke push en elke PR op een nieuwe
bekende kwetsbaarheid in een dependency, met osv-scanner tegen de database van osv.dev (#615). De
poort blokkeert alleen wat er *bijkomt*: een advisory die op de kop staat en op de basis niet.
Een kwetsbaarheid die er al stond is oude schuld; die meet de scan, maar blokkeert hij niet.

De scan zit in `pack/core` en in de binary (`internal/vulnscan`, het verborgen subcommando
`lighthouse vuln-scan`); elk taalpack declareert alleen welke lockfiles erbij horen. Hij draait op
twee plekken: in het `pre-push`-blok, zodat een kwetsbare versie de machine niet verlaat, en in CI.
Zie ook [secret-scan.md](secret-scan.md): beide scans delen het blok en het exitcontract.

## Het blok in `pre-push`

De scan heeft geen eigen blok. Het `pre-push`-blok van de secret-scan (zie
[Het blok in `pre-push`](secret-scan.md#het-blok-in-pre-push)) roept na `lighthouse secret-scan
pre-push` ook `lighthouse vuln-scan pre-push <remote> <url>` aan, op dezelfde bewaarde ref-regels
en met hetzelfde exitpatroon: exit 10 stopt de push (het subcommando gaf zijn melding al), elke
andere exit ongelijk aan 0 stopt hem met `pre-push: COULD NOT CHECK` en de naam `vuln-scan`. Zo
stopt ook een binary die `vuln-scan` nog niet kent de push, in plaats van hem door te laten.

De markers blijven `# >>> lighthouse secret-scan >>>`: `init`, `uninstall` en `level-check` vinden
zo het bestaande blok. `init` zet het blok als `secret-scan` of `vuln-scan` aan staat; elk
subcommando kijkt zelf naar zijn eigen component en geeft exit 0 als dat uit staat.

**Uitrol over worktrees.** Het blok staat in de gedeelde common git-dir, de binary is per
checkout. Een push vanuit een checkout waarvan de binary `vuln-scan` niet kent, eindigt in `COULD
NOT CHECK` tot die checkout opnieuw bouwt of `lighthouse` op `PATH` bijwerkt.

## Het subcommando

`lighthouse vuln-scan` (verborgen) heeft twee vormen:

- `lighthouse vuln-scan pre-push <remote> <url>` leest de ref-regels zoals git ze aan een
  `pre-push`-hook geeft;
- `lighthouse vuln-scan range <basis> <kop> --accept-ref <ref>` is voor CI: wat `<kop>` toevoegt
  aan `<basis>`, met de acceptlijst van `<ref>` (de tip van de default branch, nooit `<basis>`).
  Zonder `--accept-ref` is het `COULD NOT CHECK`.

Exit 0: doorgaan; exit 10: geblokkeerd (een nieuwe bevinding of `COULD NOT CHECK`). Elke andere
code leest het blok als "deze binary kent het subcommando niet". Elke blokkerende melding staat op
stderr en eindigt met een tag `[vuln-scan/<reden>]`:

| Reden | Wanneer |
|---|---|
| `new-advisory` | De kop heeft een advisory die op de basis niet staat en niet geaccepteerd is |
| `no-scanner` | osv-scanner staat niet op `PATH` |
| `wrong-version` | osv-scanner is een andere versie dan de pin, of `--version` faalt |
| `database-unreachable` | osv-scanner kon osv.dev niet bereiken (exit 129) |
| `lockfile-unread` | osv-scanner kon een lockfile niet lezen (exit 127); de melding noemt het pad |
| `bad-accept` | `[vuln_scan]` op de default branch is niet te lezen, of een acceptregel mist een veld |
| `scan-failed` | Al het andere dat de scan stopt: een onleesbaar rapport, een andere exitcode, git faalt |

Een `COULD NOT CHECK` heeft de vaste vorm `pre-push: COULD NOT CHECK — <reden>; that is not a green
light [vuln-scan/<id>]` (in `range`-vorm met `vuln-scan:` vooraan). Een nieuwe bevinding geeft per
advisory één regel en daarna de remedie:

```
pre-push: BLOCKED — go.mod: golang.org/x/text 0.3.0: GHSA-5rcv-m4m3-hfh7 (call unknown) [vuln-scan/new-advisory]
          choose a version without this advisory, or accept it in [vuln_scan] of lighthouse.toml through a merged PR
```

### De volgorde

Per ref-regel (in `range`-vorm: het ene bereik):

1. Het component `vuln-scan` staat uit: exit 0, zonder melding.
2. Verwijderingen en Entire-refs tellen niet.
3. **De basis.** In `pre-push` de merge-base van de kop met de sha van de remote, als die commit
   lokaal bestaat; anders (een nieuwe branch) met `<remote>/<default branch>`. In `range`-vorm de
   merge-base van de kop met `<basis>`; is `<basis>` geen commit (een nieuwe branch met een
   `before` van nullen, een force-push), dan met de `--accept-ref`. Zo telt een upgrade die na de
   afsplitsing op de default branch kwam, niet als nieuw op de branch. De merge-base van de kop met
   de default branch (`<remote>/<default branch>`, of de `--accept-ref`) is altijd een **tweede
   basis**: wat daar al staat, is ook niet nieuw. Zo blokkeert een `git merge origin/main` op een
   branch die al op de remote staat niet op een advisory die main al had. In `range`-vorm valt die
   tweede basis weg als hij de kop zelf is: dat is de push naar de default branch, waar alleen
   `before` de basis is. Geeft git een URL als `<remote>` (`git push https://…/r.git feat`), dan
   telt de remote met die URL (`git remote -v`). Bestaat `<remote>/<default branch>` lokaal niet,
   dan is de lokale default branch de laatste kandidaat voor de basis, behalve als die de kop zelf
   is (de eerste push van de default branch).
4. Raakt het bereik basis..kop geen triggerpad uit de scope (zie hieronder): exit 0, zonder
   osv-scanner en zonder netwerk. Zonder basis telt een lockfile in de kop als trigger.
5. osv-scanner niet op `PATH`, of een andere versie dan de pin: `COULD NOT CHECK`.
6. Lees `[vuln_scan]` (zie [De acceptlijst](#de-acceptlijst)).
7. Scan de basis (of beide bases: hun bevindingen samen zijn de bestaande) en de kop: elk een
   uitgepakte boom (`git archive`), nooit de werkmap, want een push kan een andere branch dan
   HEAD sturen. De basis alleen met zijn lockfiles en zonder
   bereikbaarheidsanalyse, de kop met de hele boom en met de Go-bereikbaarheidsanalyse
   (`--call-analysis=go`).
8. Trek de bestaande en de geaccepteerde bevindingen af; blokkeer op wat overblijft.

**Zonder basis** (de eerste push van een repo, of een geschiedenis zonder gemeenschappelijke
commit) blokkeert de scan nooit: alles zou "nieuw" zijn, en dat is oude schuld. Hij meet dan als
het kan (`vuln-scan: no base to compare <sha> with; measured only`) en geeft anders één regel
`vuln-scan: not measured (no base to compare with): …`.

### Hoe osv-scanner draait

osv-scanner draait **één keer per lockfile** (`scan source --format json --lockfile=<pad>`), zodat
elke lockfile zijn eigen exitcode heeft en een onleesbare lockfile zich niet achter de bevindingen
van een andere verstopt:

| Exit | Betekenis |
|---|---|
| `0` | schoon |
| `1` | bevindingen (het JSON-rapport wordt gelezen) |
| `128` | geen pakketten in de lockfile: schoon |
| `129` | `COULD NOT CHECK` (`database-unreachable`) |
| `127` | `COULD NOT CHECK` (`lockfile-unread`) |
| `130` en elke andere | `COULD NOT CHECK` (`scan-failed`) |

osv-scanner krijgt altijd `--config=<tijdelijk leeg bestand>`: een `osv-scanner.toml` in de
gepushte boom filtert dus geen bevinding weg. Een uitzondering hoort in de acceptlijst.

### Wat "erbij komt"

- **De sleutel** van een bevinding is (repo-relatief pad van de lockfile, pakketnaam, groep). De
  groep is de groepering van osv-scanner: een GHSA- en een CVE-ID voor hetzelfde lek tellen als
  één. Een bevinding op de kop is bestaand als de basis in dezelfde lockfile hetzelfde pakket heeft
  met een advisory die een ID of alias deelt. Een upgrade die onder hetzelfde advisory blijft
  vallen is dus niet nieuw; een nieuw project met een kwetsbaar pakket wel, ook als een ander
  project in de repo dat pakket al had.
- **Go `stdlib`** telt nooit: de `go`- of `toolchain`-regel van `go.mod` is een minimumversie, niet
  de toolchain die draait. Lighthouse bewaakt zijn eigen `stdlib` wel, dagelijks, met
  [`.github/workflows/vulnwatch.yml`](../.github/workflows/vulnwatch.yml): zijn releases worden
  met precies de versie uit `go.mod` gebouwd. Een issue dat iemand zelf sluit, komt pas terug bij
  een andere kwetsbaarheid. De pin van govulncheck staat in die workflow (`GOVULNCHECK_VERSION`).
- **Bereikbaarheid** verrijkt alleen de melding: `called`, `not called` of `call unknown` (de
  analyse kon niet draaien, bijvoorbeeld zonder `go` op `PATH`, of zonder code die de module
  importeert). Een nieuwe bevinding blokkeert in alle drie de gevallen, ook `not called`: wat
  vandaag niet wordt aangeroepen, kan morgen wel. `call unknown` is geen `COULD NOT CHECK`.
- **Bestaande bevindingen** geven één meetregel op stderr, zonder blokkade:
  `vuln-scan: <n> existing advisory(ies) not blocking; <m> accepted`, met de gebruikte
  acceptregels erachter (`<id> until <datum>`).

## De scope

Elk taalpack declareert in `pack/<taal>/vuln-scan.toml` welke bestanden osv-scanner scant
(`lockfiles`) en welke bestanden daarnaast een scan waard zijn (`triggers`, de manifests). Een
push die geen van beide raakt, scant niets.

| Pack | Lockfiles | Extra trigger |
|---|---|---|
| go | `go.mod` | — |
| python | `uv.lock`, `poetry.lock`, `pylock.toml`, `pdm.lock`, `Pipfile.lock`, `requirements*.txt` | `pyproject.toml` |
| node | `package-lock.json`, `pnpm-lock.yaml`, `yarn.lock`, `bun.lock` | `package.json` |
| expo | als node | als node |

De patronen gelden op de basisnaam, op elke diepte, voor bestanden die git volgt. De scope is de
vereniging van de packs in `.lighthouse/manifest.toml` van de werkmap en van de default branch: een
push of PR die een pack uit het manifest haalt, haalt het niet uit de scope. Een lockfile van een
ecosysteem zonder pack (bijvoorbeeld `Cargo.lock`) valt erbuiten. Lighthouse zelf installeert `core`, `go` en `node`, dus
zijn eigen `uv.lock` valt buiten de scope.

Een pad met een segment `testdata` valt altijd buiten de scope: fixtures dragen bewust oude
versies. Meer uitsluiten kan met fnmatch-globs op het repo-relatieve pad in `lighthouse.toml`:

```toml
[vuln_scan]
exclude = ["vendor/**"]
```

## De acceptlijst

Een advisory zonder veilige versie kan geaccepteerd worden, met ID, reden en vervaldatum:

```toml
[vuln_scan]
exclude = ["vendor/**"]

[[vuln_scan.accept]]
id = "GHSA-xxxx-xxxx-xxxx"
reason = "geen gefixte versie; de kwetsbare functie draaien we niet"
until = "2027-03-01"
```

- `id` mag elke alias van het advisory zijn; de vergelijking gebruikt de aliassen uit het rapport
  van osv-scanner. `id`, `reason` en `until` zijn verplicht; `until` is `JJJJ-MM-DD`. Een regel die
  daar niet aan voldoet, of een `[vuln_scan]` die niet te lezen is, is `COULD NOT CHECK`
  (`bad-accept`) met de regel erbij.
- Een regel telt tot en met zijn `until` (UTC). Daarna telt hij niet meer. Een verlopen regel voor
  een advisory dat al op de basis stond verandert niets: dat is een bestaande bevinding. Een
  geaccepteerde bevinding die ook op de basis staat, telt als bestaand, niet als geaccepteerd.
- **Alleen van de default branch.** `exclude` en de acceptlijst komen uit `lighthouse.toml` op
  `<remote>/<default branch>` (pre-push) of de `--accept-ref` (CI), nooit uit de gepushte boom of
  de werkmap. Een regel die in dezelfde push of PR bijkomt, telt dus niet; hij werkt pas na de
  merge, na een menselijke review. Een agent kan een uitzondering voorstellen, maar niet in
  dezelfde push laten werken. Hetzelfde geldt voor `exclude`: anders kon een push zijn eigen
  lockfile uitsluiten.
- **De default branch** leest `pre-push` uit `forge.default_branch` van de `lighthouse.toml` in de
  worktree (`lighthouse config forge.default_branch`). Is die niet te lezen (een kapotte
  `lighthouse.toml`), dan blokkeert elke push met `COULD NOT CHECK`, ook een push zonder
  dependencywijziging: dat lezen komt vóór de vraag of het bereik een triggerpad raakt.
- **Een ontbrekende ref.** Bestaat `<remote>/<default branch>` lokaal niet, dan scant de scan zonder
  acceptlijst en zonder `exclude`, met één regel `vuln-scan: no <ref>; no accept list or exclude
  applied`: strenger, nooit groener. Geeft git het blok een URL als `<remote>` (`git push
  https://… feat`), dan zoekt de scan de remote met die URL op in `git remote -v` en leest hij
  `<die remote>/<default branch>`. Heeft geen remote die URL, dan is `<url>/<default>` geen ref en
  geldt hetzelfde: geen acceptlijst. De basis van een *nieuwe* branch is in die gevallen de
  merge-base met de lokale default branch (zie [De volgorde](#de-volgorde)); de acceptlijst komt
  nooit van de lokale default branch, want die is niet gemerged. Is er ook lokaal geen default
  branch, dan meet de scan alleen; draait de ontvangende repo de workflow, dan scant CI het bereik
  daarna wel.
- Een repo zonder `lighthouse.toml` op die ref heeft een lege acceptlijst.

## De stand

Het component `vuln-scan` staat uit op `light` en aan op `standard` en `strict` (zie
[levels.md](levels.md)), net als `secret-scan`; een `light`-repo hoeft dus geen osv-scanner te
installeren. Een override in `[components]` van `lighthouse.toml` werkt zoals voor elk component.
Op `off` geeft het subcommando exit 0, en installeert `init` de workflow niet. Die `off` telt
alleen als `.lighthouse/components.toml` hem ook op de default branch heeft (dezelfde ref als de
acceptlijst): een push of PR die de poort in dezelfde wijziging uitzet, wordt toch gescand. Uitzetten
gaat dus, net als een acceptregel, via een gemergde PR.

`level-check` (SessionStart, blokkeert nooit) meldt één regel als `vuln-scan` op `on` staat en
`.git/hooks/pre-push` het blok niet heeft, met dezelfde remedie als voor `secret-scan`:
`lighthouse init --upgrade`.

Elk taalpack noemt osv-scanner in zijn `requires.toml` met `vuln-scan` als unit. Een omgeving
zonder de gepinde osv-scanner (een devcontainer, een host met een timer) blokkeert elke push die
een lockfile of manifest raakt met `COULD NOT CHECK`. Een push zonder zo'n wijziging heeft
osv-scanner niet nodig.

## De osv-scanner-pin

Lighthouse accepteert één osv-scanner-versie: `OSVScannerVersion` in `internal/vulnscan` (nu
`2.7.1`; licentie Apache-2.0, getoetst in het commentaar bij de constante). De scan leest de
versie uit de regel `osv-scanner version:` van `osv-scanner --version`, zonder witruimte en
voorloop-`v`. Een andere versie is `COULD NOT CHECK` met de gepinde versie en de installatie-URL
(<https://google.github.io/osv-scanner/installation/>).

De pin staat op twee plekken: de constante, en `VERSION` en `SHA256` in
`pack/core/workflows/vuln-scan.yml` (met de geïnstalleerde kopie
`.github/workflows/lighthouse-vuln-scan.yml`). `TestVulnScanWorkflowPinMatchesBinary` faalt als de
workflow en de constante uiteenlopen. **Ophogen is één PR** die de constante, `VERSION` en `SHA256`
(van `osv-scanner_linux_amd64` van die release) samen wijzigt, met de licentie opnieuw getoetst,
en daarna `lighthouse init --upgrade` voor de geïnstalleerde kopie.

## De workflow in CI

Met `vuln-scan` aan installeert `lighthouse init` `.github/workflows/lighthouse-vuln-scan.yml`
(bron: `pack/core/workflows/vuln-scan.yml`, de unit van het component `vuln-scan`), en `init
--upgrade` houdt hem bij. Op `light` installeert `init` hem niet. Lighthouse draait dezelfde
workflow zelf; zijn eigen `ci.yml` heeft geen tweede kopie. De workflow, job `osv-scanner`, op
elke `pull_request` en `push`, met `contents: read` en actions gepind op SHA:

1. Checkt de repo volledig uit (`fetch-depth: 0`).
2. Installeert de gepinde osv-scanner, met een sha256-controle van de binary.
3. Haalt de lighthouse-binary van de versie in `.lighthouse/manifest.toml`, zoals
   `lighthouse-unblock-dependents.yml`: de release-binary met `gh release download`, gecontroleerd
   tegen `SHA256SUMS`. Bij `version = "dev"` bouwt hij de binary uit de checkout zelf. Let op: een PR
   kan zo `version = "dev"` zetten en zijn eigen code laten bouwen; dat telt alleen als je deze
   check verplicht maakt voor een merge.
4. Draait `lighthouse vuln-scan range "$BASE" "$HEAD" --accept-ref "origin/$DEFAULT"`: bij een PR
   de PR-basis en -kop, bij een push `github.event.before` en de gepushte sha, met de default
   branch van de repo uit het event. De binary rekent de merge-base zelf uit, en neemt de
   merge-base met de default branch als tweede basis mee (zie
   [De volgorde](#de-volgorde)). Elke waarde van GitHub komt via `env` binnen.

**Het bewijs dat de scan in CI draait.** `lighthouse lint check` geeft een bevinding
`vuln-scan — <wat ontbreekt>` als `vuln-scan` aan staat en de geïnstalleerde workflow ontbreekt, of
als zijn `VERSION` niet gelijk is aan `OSVScannerVersion` (zie [lint-check.md](lint-check.md)). Op
GitLab installeert `init` geen workflows en slaat de check dit over.

## Tests

- Elke blokkerende reden heeft een canary in `internal/canary`, met een stub van osv-scanner.
- `e2e/vulnscan_test.go` draait de echte, gepinde osv-scanner tegen osv.dev: een `main` met een
  schone `go.mod` en een kwetsbare `package-lock.json` (bestaande schuld), en een branch die een
  kwetsbare Go-module en een tweede, schone `package-lock.json` toevoegt. De test eist exit 10,
  alleen `new-advisory`-regels voor `go.mod` en `golang.org/x/text`, geen regel over een
  `package-lock.json`, geen `lockfile-unread` en minstens één bestaande bevinding in de meetregel.
  Zonder osv-scanner op `PATH`, met een andere versie of zonder netwerk slaat hij over.

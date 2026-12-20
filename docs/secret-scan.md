# Secret-scan bij push

Elke repo met lighthouse op stand `standard` of `strict` scant elke push met gitleaks voordat die
de machine verlaat: het commitbereik dat de remote nog niet heeft, en de Entire-checkpoints onder
`refs/entire/*` per blob (#194, #198, #618). De scan zit in `pack/core` en in de binary; er staat
geen script in de repo dat de hook moet vinden.

## Het blok in `pre-push`

`lighthouse init` (en `init --upgrade`) zet bovenaan `.git/hooks/pre-push` van de common git-dir
een blok tussen `# >>> lighthouse secret-scan >>>` en `# <<< lighthouse secret-scan <<<`, met
`#!/bin/sh` als het bestand nieuw is. De rest van de hook, zoals de regel van entire, blijft staan
en komt na het blok. Het sjabloon is `pack/core/scripts/secret-scan-block.sh`; `init` installeert
het ook als `.lighthouse/scripts/secret-scan-block.sh`. Pas het blok nooit met de hand aan: een
volgende `init` zet het terug.

Het blok:

1. bewaart de ref-regels van stdin, want de rest van de hook heeft ze ook nodig;
2. kiest de binary met dezelfde regel als `run.sh`: `.lighthouse/bin/lighthouse` van de pushende
   checkout alleen in lighthouse' eigen `dev`-checkout, zonder `.lighthouse/bin/use-path` en als
   `.lighthouse/bin/stamp` gelijk is aan HEAD; anders `lighthouse` op `PATH`. Een verouderde
   checkout-binary is de laatste keus, als `PATH` niets heeft;
3. draait `lighthouse secret-scan pre-push <remote> <url>` met die regels;
4. stopt de push bij exit 10 (het subcommando gaf zijn melding al), en bij elke andere exit
   ongelijk aan 0 of zonder binary met `pre-push: COULD NOT CHECK` en de remedie: `git merge
   origin/<default branch>` en opnieuw bouwen, of `lighthouse self-update`;
5. draait daarna `lighthouse vuln-scan pre-push <remote> <url>` met dezelfde regels, met dezelfde
   exit-regels (zie [vuln-scan](vuln-scan.md));
6. zet stdin terug voor de rest van de hook.

Het blok is idempotent: een tweede `init` verandert niets. Het blok van het oude
`tools/hooks/install.sh` vervangt `init` door het nieuwe. Het blok is niet getrackt en geen deel
van het plan van `init`: `init` zet het na een bevestigde apply, ook bij `No changes.`, en meldt
`secret-scan block installed|removed` op stderr; een ongewijzigd blok zegt niets. `uninstall` haalt het blok weg en laat
de rest van `pre-push` staan.

Met `core.hooksPath` gezet (husky, lefthook, pre-commit) leest git `.git/hooks/pre-push` niet.
`init` schrijft dan geen blok en meldt `COULD NOT CHECK — core.hooksPath is set; the secret scan
is not installed`.

**Uitrol over worktrees.** Het blok staat in de gedeelde common git-dir en geldt dus direct voor
elke worktree, maar de binary is per worktree. Een branch van vóór #618 bouwt een
`.lighthouse/bin/lighthouse` zonder `secret-scan`: een push daarvandaan eindigt in `COULD NOT
CHECK` als er ook geen `lighthouse` op `PATH` is. De melding noemt dan het bouwcommando
(`go build -o .lighthouse/bin/lighthouse ./cmd/lighthouse`, daarna de stamp bijwerken).

## Het subcommando

`lighthouse secret-scan pre-push <remote> <url>` (verborgen) leest de ref-regels zoals git ze aan
een `pre-push`-hook geeft. Exit 0: doorgaan; exit 10: geblokkeerd (een vondst, een regel van
entire, of `COULD NOT CHECK`). In deze volgorde:

1. Zonder werkboom: `COULD NOT CHECK`.
2. Mag entire zelf pushen (`strategy_options.push_sessions` niet `false`): geblokkeerd, want entire
   pusht met `git push --no-verify`, langs deze scan.
3. Verwijderingen tellen niet. Een entire-ref (`refs/entire/*`, `refs/heads/entire/*`) naar een
   remote die niet de checkpoint-remote is: geblokkeerd. `refs/entire/*` gaat naar de blobscan,
   de rest naar het commitbereik, met `^<remote sha>` als die commit lokaal bestaat.
4. Niets te sturen: exit 0, zonder gitleaks.
5. gitleaks niet op `PATH`, of een andere versie dan de pin: `COULD NOT CHECK`, ook voor een
   remote die een lokaal pad is.
6. De checkpoints: de blobscan hieronder, begrensd, met de ledger.
7. Het commitbereik: één begrensde `gitleaks git <toplevel> --log-opts=<tips> [--not
   <remote-exclusion>]`.

`.gitleaks.toml` komt uit de toplevel van de pushende checkout. Ontbreekt hij, dan gebruikt de scan
`[extend] useDefault = true` uit een tijdelijk bestand; een push blokkeert dus niet alleen omdat
het bestand nog niet in de checkout staat. `init` zaait een `.gitleaks.toml` met die inhoud als de
repo er geen heeft en raakt een bestaande nooit aan. Een vals-positief hoort in `.gitleaks.toml`,
zodat CI en de hook het eens zijn.

## De stand

Het component `secret-scan` staat uit op `light` en aan op `standard` en `strict` (zie
[levels.md](levels.md)); een `light`-repo hoeft dus geen gitleaks te installeren. Er is geen stand
`log`: voor een git-hook betekent die niets. Op `off` haalt `init` een blok van een eerdere run
weg. Een override in `[components]` van `lighthouse.toml` werkt zoals voor elk component.

`level-check` (SessionStart, blokkeert nooit) meldt één regel als `secret-scan` op `on` staat en
`.git/hooks/pre-push` het blok niet heeft: `lighthouse: secret-scan is on but .git/hooks/pre-push
has no secret-scan block — run lighthouse init --upgrade`. Zo valt een verse clone, een tweede
machine of een `entire enable --force` (die `pre-push` herschrijft) meteen op. Heeft de hook het
blok maar geen uitvoerbits (buiten Windows), dan slaat git hem over en meldt `level-check`
`… .git/hooks/pre-push is not executable, so git skips it — run lighthouse init --upgrade`;
`init --upgrade` zet de bits terug. Met `core.hooksPath`
gezet meldt het `COULD NOT CHECK`. Een `components.toml` van vóór #618 noemt `secret-scan` niet en
telt hem dus als `on`: tussen de upgrade van de binary en `init --upgrade` waarschuwt `level-check`
al, met de juiste remedie.

## De gitleaks-pin

Lighthouse accepteert één gitleaks-versie: `GitleaksVersion` in `internal/secretscan` (nu
`8.30.1`). De scan vergelijkt de uitvoer van `gitleaks version` na het weghalen van witruimte en
één voorloop-`v`; elke installatiewijze die die versie print is goed. Een andere versie is `COULD
NOT CHECK` met de gepinde versie en de installatie-URL
(<https://github.com/gitleaks/gitleaks#installing>).

De pin staat op drie plekken: de constante, `VERSION` en `SHA256` in
`pack/core/workflows/secret-scan.yml` (de workflow die elke repo krijgt, zie
[De workflow in CI](#de-workflow-in-ci)), en `VERSION` en `SHA256` in de job `secret-scan` van
`.github/workflows/ci.yml`, die gitleaks alleen nog installeert voor de tests.
`TestSecretScanWorkflowPinMatchesBinary` faalt als de pack-workflow en de constante uiteenlopen,
`TestGitleaksPinMatchesCI` als `ci.yml` en de constante uiteenlopen. Ophogen is één PR die alle drie
wijzigt. Daarna begint de ledger opnieuw, want zijn sleutel bevat de uitvoer van `gitleaks
version` (zie hieronder).

### Waar de gepinde gitleaks staat

Elke omgeving die pusht, heeft gitleaks in de gepinde versie nodig; lighthouse installeert hem
niet zelf. Zonder die versie blokkeert elke push met `COULD NOT CHECK` (zie
[Het subcommando](#het-subcommando)).

| Omgeving | Bron | Controle bij installeren |
|---|---|---|
| De gedeelde devcontainer: controller-runs en het profiel `software` van de kenn-forge-workspaces | `ARG GITLEAKS_VERSION` in `.devcontainer/Dockerfile` van paia (`personal_ai_agent`), naar `/usr/local/bin` | sha256 tegen `checksums.txt` van dezelfde release |
| De host (Beelink): de checkpoint-push-timer en interactieve sessies | het release-archief in `~/.local/bin`; de unit zet die map vooraan in `PATH` (zie [Host-deploy](#host-deploy)) | `SHA256` uit `pack/core/workflows/secret-scan.yml` |
| CI | de workflows hierboven | `SHA256` in de workflow |

Op de Mac draaien geen controller-runs of workspaces die pushen; daar is gitleaks alleen nodig voor
een eigen interactieve push, met het archief voor macOS en de sha256 uit zijn `checksums.txt`.

Installeren op de host, met de versie en de sha256 van de pin:

```sh
V=8.30.1
SHA256=551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb
curl -fsSLo /tmp/gitleaks.tgz \
  "https://github.com/gitleaks/gitleaks/releases/download/v$V/gitleaks_${V}_linux_x64.tar.gz"
echo "$SHA256  /tmp/gitleaks.tgz" | sha256sum -c -
tar -xzf /tmp/gitleaks.tgz -C ~/.local/bin gitleaks && rm /tmp/gitleaks.tgz
gitleaks version
```

**Bij het ophogen van de pin** gaan de devcontainer en de host mee, buiten deze repo. De
lighthouse-binary bepaalt welke versie de scan eist, en de devcontainer gebruikt de binary van de
host (`~/go/bin`, gemount op `/opt/lighthouse/bin`). Daarom wisselen ze samen:

1. Merge de PR in lighthouse die de pin ophoogt.
2. Hoog in paia `ARG GITLEAKS_VERSION` op en bouw het devcontainer-image opnieuw.
3. Installeer op de host de nieuwe lighthouse-binary en direct daarna de nieuwe gitleaks (het blok
   hierboven, met de nieuwe `V` en `SHA256`).
4. Maak de devcontainer opnieuw aan met het nieuwe image.

Tussen stap 3 en 4 blokkeert een push in de devcontainer met `COULD NOT CHECK`. Dat is het
verwachte venster, geen fout.

## De workflow in CI

`lighthouse init` installeert `.github/workflows/lighthouse-secret-scan.yml` (bron:
`pack/core/workflows/secret-scan.yml`) in elke repo, en `init --upgrade` houdt hem bij. Lighthouse
zelf gebruikt dezelfde workflow; de job `secret-scan` in `ci.yml` houdt alleen de tests met
gitleaks. De workflow, job `gitleaks`:

1. Checkt de repo volledig uit (`fetch-depth: 0`).
2. Slaat zichzelf over zonder `.gitleaks.toml` in de repo: de job is dan groen, met een regel in het
   log. `init` zaait dat bestand alleen als `secret-scan` aan staat, dus de stand `off` van `light`
   geeft een groene, overgeslagen job.
3. Installeert dezelfde gitleaks als de pre-push-scan (de pin hierboven), met een sha256-controle
   van het archief.
4. Scant bij een PR het commitbereik `base..head`, en bij een push `before..after`. Heeft een push
   geen bruikbare `before` (een nieuwe branch heeft een `before` van alleen nullen, en bij een
   force-push is hij weg), dan scant hij op de standaardbranch (de standaardbranch van de repo, uit het
   push-event) de hele historie die vanaf de gepushte commit bereikbaar is, en op een andere branch
   wat de push toevoegt aan `origin/<standaardbranch>`. Is een eindpunt van het bereik onbekend, dan
   faalt de stap, want gitleaks zelf geeft dan exit 0.

De scan gebruikt de `.gitleaks.toml` van de repo en `--redact`, net als de pre-push-scan.

**Afwijking: de stand volgt het bestand.** De workflow volgt de stand van `secret-scan` via de
aanwezigheid van `.gitleaks.toml`, niet via een eigen plaatsing per stand. Een repo op `light`
met een eigen `.gitleaks.toml`, of een repo die van `standard` naar `light` ging en het bestand
hield, draait de scan dus wel; `init` verwijdert een bestaande `.gitleaks.toml` nooit.

Een omgeving zonder de gepinde gitleaks (een devcontainer, een host met een timer) blokkeert elke
push met `COULD NOT CHECK`. Dat is bedoeld; waar gitleaks staat, staat in
[Waar de gepinde gitleaks staat](#waar-de-gepinde-gitleaks-staat).

## De scan van checkpoints

Entire legt agentsessies vast als checkpoints onder `refs/entire/*`. Een checkpoint is een
letterlijke kopie van het transcript, dus alles wat een agent las staat erin; de checkpoints mogen
alleen naar de private checkpoint-remote. De rest van deze pagina beschrijft de scan van de
checkpoints (#198). De gewone branches gaan door `gitleaks git` over het commitbereik, met dezelfde
`.gitleaks.toml` als CI.

Wat de remote al heeft, scant de hook niet opnieuw: in het commitbereik de shas die git per ref aan
de hook geeft, in beide modi de remote-tracking refs (`--not --remotes=<naam>`). Die laatste volgen
de fetch-URL.
Daarom tellen ze alleen voor een geconfigureerde remote met precies één URL, waarnaar ook de push
gaat (`git remote get-url --push --all <naam>` geeft hetzelfde als `git remote get-url --all
<naam>`). Met een aparte `pushurl`, een tweede URL, of een push naar een kale URL sluit `--remotes`
niets uit: de push-repo kan missen wat de fetch-repo heeft. De regel staat één keer in `internal/checkpointscan`
(de hook roept hem rechtstreeks aan; met de hand via `lighthouse checkpoint-scan remote-exclusion <naam>`).

### Waarom per blob, en begrensd

Op 2026-11-01 legde één `gitleaks git` over alle checkpoints de host plat: 7–10 GB RSS, swap vol.
Elke checkpoint is een root-commit, dus voor `gitleaks git` is de diff de hele boom, en bestanden
als `full.jsonl` staan in elke boom opnieuw. Over 2671 tips waren dat 16.026 blob-vermeldingen
(9,18 GB) tegen 8593 unieke blobs (0,61 GB). Daarom scant het verborgen subcommando `lighthouse checkpoint-scan` elke
unieke blob één keer, in batches, elke gitleaks-run in een systemd-scope met een plafond.

### Blobmodus en ledger

`lighthouse checkpoint-scan scan --remote <naam> <ref>=<sha>…` (de hook doet hetzelfde, in zijn eigen proces, voor `refs/entire/*`):

1. Bepaalt de blobs die de remote mist (`git rev-list --objects`, met `--not --remotes=<naam>` alleen
   als de push naar de enige fetch-URL gaat; zie boven).
2. Haalt de blobs weg die de ledger al schoon kent.
3. Zet de rest op grootte in batches van ca. 64 MB, schrijft elke blob als bestand naar een
   tijdelijke map, met een newline vóór de inhoud, en draait `gitleaks dir .` in die map met
   `.gitleaks.toml`, begrensd.
4. Controleert dat gitleaks alle geschreven bytes scande (zie hieronder).
5. Schrijft na elke batch de blobs zonder finding in de ledger (atomair), en meldt per batch
   `secret-scan: batch 3/12, 64 MB, 0 findings`.

Wat de blobmodus garandeert: elke unieke blob die de remote mist, scant gitleaks volledig, of de
batch telt als niet te scannen (`COULD NOT CHECK`, niets ervan in de ledger). Een checkpoint is een
root-commit, dus `gitleaks git` zou dezelfde inhoud zien. Toch is de blobmodus daar niet vanzelf
gelijk aan; de verschillen en wat `checkpoint-scan` ertegen doet:

- `gitleaks dir` (8.30.1) slaat een bestand over waarvan de eerste bytes het magic number van een
  binair type zijn (zip, gzip, ELF, PDF, RTF, SQLite, OLE en meer), ook als git het als tekst ziet
  en `gitleaks git` het wel scant. De newline vooraan haalt dat weg: geen type begint daarmee.
  Matches blijven gelijk (gemeten, ook voor een match aan het begin van de blob); alleen
  regelnummers schuiven één op, en `checkpoint-scan` meldt die niet.
- gitleaks draait in de tijdelijke map op `.`, dus het pad waarop zijn pad-allowlists werken is het
  kale blob-id. Op het absolute pad maakte een `TMPDIR` onder bijvoorbeeld `node_modules/` (in de
  standaard-allowlist) elke blob schoon. Zo doet ook een `.gitleaksignore` van de repo niet mee.
- gitleaks meldt `scanned ~<n> bytes`. Is dat minder dan de batch op schijf (een binair type op een
  vaste offset voorbij de eerste byte, zoals `ustar` op 257 bij tar; een pad-allowlist; een
  groottegrens), of ontbreekt de melding, dan geeft de batch `secret-scan: COULD NOT CHECK —
  gitleaks scanned <n> of <m> bytes in batch <i>; it skipped <blob-id>`.
- Een blob die git binair vindt (een NUL in de eerste 8000 bytes) slaat `gitleaks git` over; de
  blobmodus scant hem wel.

Wat overblijft:

- Een blob die gitleaks ondanks de newline overslaat (de bytetelling klopt niet) maakt de hele batch
  `COULD NOT CHECK`. Daarmee stopt de scan bij die batch: latere batches komen niet in de ledger.
  `push` pusht dan niets (het haalt een oude `held.txt` weg) en de hook blokkeert elke push waarvan
  de ongescande set die blob bevat. Verder komen: drop de checkpoint, of scan hem met de hand.
- De bytetelling leest een logregel van gitleaks. Verandert die in een nieuwe versie, dan is elke
  batch `COULD NOT CHECK`: dicht, niet open.

`refs/heads/entire/*` (shadow branches, `entire/checkpoints/v1`) staan op de
werkbranch en gaan, net als gewone refs, door `gitleaks git` over het commitbereik; ze mogen wel
alleen naar de checkpoint-remote.

De ledger staat in `<git-common-dir>/lighthouse/secret-scan/clean-<sleutel>.txt`, gedeeld door alle
worktrees van een clone en nooit in een commit. De sleutel is de sha256 van de bytes van
`.gitleaks.toml`, de uitvoer van `gitleaks version` en de scanmethode (`SCAN_METHOD` in `internal/checkpointscan`).
Verandert een van de drie, dan begint een nieuwe ledger en volgt een volledige herscan; zo telt een
ledger van vóór de newline en de bytetelling niet meer. Alleen blobs zonder finding uit een batch
die afrondde (rc 0, of rc 1 met een gelezen rapport) en volledig gescand is, komen erin.

Uitslag van `scan`: exit 0 schoon, 1 bevindingen (per ref het pad, het regel-id van gitleaks en de
geredigeerde match), 2 geblokkeerd of afgebroken op het geheugenplafond (een grens: een uitkomst
van de scan, geen fout van de tool), 3 `COULD NOT CHECK` (een fout van de tool: een ontbrekende
config, een batch die gitleaks niet kan scannen, een ledger die niet te schrijven is; nooit 1).

Is er meer dan 256 MB ongescand, dan scant de hook niet maar blokkeert
hij met `pre-push: BLOCKED — <n> checkpoint blobs (<mb> MB) are not yet scanned`; draai dan `push`.
Eén vuile ref blokkeert de hele hook-push, want een hook kan niet half doorlaten.

## De begrensde scan

Elke gitleaks-run loopt via `lighthouse checkpoint-scan run-bounded` in:

```
systemd-run --user --scope --quiet -p MemoryMax=<max> -p MemorySwapMax=0 -p CPUQuota=<quota> --collect \
  [--slice=<slice>] -- env GOMAXPROCS=<n> choom -n 800 -- nice -n 10 gitleaks …
```

Sleutels in `[host]` van `host.toml`, alle optioneel:

| Sleutel | Standaard | Betekenis |
|---|---|---|
| `scan_memory_max` | `2G` | `MemoryMax` van de scope; zonder swap |
| `scan_cpu_quota` | `200%` | `CPUQuota`; `GOMAXPROCS` volgt eruit |
| `gate_slice` | niet gezet | alleen als gezet gaat de scope in deze slice (zet hier de eigen slicenaam van de host); de test-gate gebruikt dezelfde sleutel, zie [test-gate.md](test-gate.md) |

Een batch die op het plafond sneuvelt (rc 137 of SIGKILL; `memory.events` bleek na het einde van
de scope onbetrouwbaar) geeft `secret-scan: ABORTED at memory ceiling (<max>) in batch <i>; raise
host.scan_memory_max or lower the batch size`. De push blokkeert en de batch komt niet in de
ledger. Een andere rc geeft `secret-scan: COULD NOT CHECK — gitleaks exited <rc> in batch <i>`.

Zonder systemd (geen `systemd-run`, geen user-bus of geen `choom`) draait de scan zonder plafond
maar wel in batches, met `GOMAXPROCS` en `nice`, en meldt `secret-scan: no memory ceiling: <reden>`.

Meer dan 200 findings van één regel in één batch geeft `secret-scan: <n> findings for rule
<regel-id> in one batch; an allowlist is probably missing for this pattern (sample: <match>)`,
met `<regel-id>` het id van de gitleaks-regel. Dat blokkeert in de
hook; `push` gaat door (zie hieronder).

## De eerste push: `push`

```
lighthouse checkpoint-scan push https://github.com/CorneeldH/lighthouse-checkpoints.git
```

Er is geen git-remote voor de checkpoints; de URL komt uit `checkpoint_remote` in
`.entire/settings.json`. Een push gaat naar de checkpoint-remote als de remote de naam uit
`checkpoint_push_remote` heeft, of als de URL precies de host van de forge heeft (`github.com`,
`gitlab.com`; als `https://`, `http://`, `ssh://`, `git://` of `[user@]host:`) en precies
`<owner>/<repo>` als pad, eventueel met `.git` of een `/` erachter. Een andere host, ook
`notgithub.com` of `github.com.evil.com`, of de forge in het pad of de query van een andere host,
telt niet. `push` weigert als dit niet de checkpoint-remote is, of zolang entire zelf
mag pushen: er is een `.entire/settings*.json` gelezen, `enabled` is daarin niet `false` en
`strategy_options.push_sessions` is niet `false`. Het:

1. Scant alle `refs/entire/*` die de remote mist (zelfde batches en begrenzing, ledger bijgewerkt).
2. Schrijft de vuile refs naar `held.txt`, naast de ledger.
3. Pusht de schone refs als de commits die het scande (`<sha>:<ref>`, niet wat de ref bij de push
   houdt) met `git push --atomic`, in brokken van maximaal 500 refs, dus door de pre-push-hook;
   die vindt alles in de ledger en is snel. Faalt een brok, dan landt niets van dat brok en
   stopt `push`; `<k> of <n> clean refs pushed` klopt dus.
4. Eindigt met `<n> pushed, <m> held — see <pad>`. Exit 0 als niets vuil is, 1 bij vuile refs, 2
   als er niets (of niet alles) gepusht is omdat de push geblokkeerd werd, op het geheugenplafond
   werd afgebroken of een brok niet landde (grenzen en uitkomsten van de push, geen fout van de
   tool), en 3 bij `COULD NOT CHECK` (een fout van de tool, ook een batch die gitleaks niet kan
   scannen of een ledger die niet te schrijven is; dan pusht ook niets). Een afgebroken scan pusht niets en verwijdert
   `held.txt` van een eerdere run; de volgende run gaat verder vanaf de ledger en schrijft
   `held.txt` opnieuw.

Met `--report-rss` meldt `push` per batch `secret-scan: batch <i>/<n> peak RSS <m> MB` op stderr
(`unknown` als de piek niet te meten is). De vlag is bedoeld voor de journal van de timer (zie
[Host-deploy](#host-deploy)); zonder vlag blijft die regel weg.

`push` stopt niet bij het findings-plafond: de blobs met een finding blijven uit de ledger, hun
refs gaan naar `held.txt`, de melding staat bovenaan het overzicht, en de schone refs gaan uit de
deur.

Let op: het blok in `.git/hooks/pre-push` draait de `lighthouse` van de pushende checkout
(`.lighthouse/bin/lighthouse`) of die op `PATH`. Push checkpoints alleen vanuit een checkout op
`main`, met een binary die `secret-scan` kent; een oudere binary geeft `COULD NOT CHECK`.

## `held.txt`

`<git-common-dir>/lighthouse/secret-scan/held.txt` wordt bij elke `push` herschreven, en weggehaald
als de scan afbreekt. Eerst de
meldingen van het findings-plafond, dan één blok per vuile ref: de ref, daarna per finding
`  <pad>  <regel-id>  <geredigeerde match>`.

## Een vuile checkpoint vrijgeven

- **Vals-positief:** zet een allowlist op de `match` in `.gitleaks.toml`, nooit op `paths`. De
  sleutel van de ledger verandert dan, dus de volgende run herscant alles; draai `push` opnieuw.
- **Echt secret:** roteer het secret en drop de checkpoint.

## Host-deploy

De host heeft een `lighthouse`-binary mét `checkpoint-scan` nodig (geen Go-toolchain en geen python3):
eerst releasen en de host upgraden, dan pas de hook en de unit op de host omzetten. De hook weigert
te pushen (`COULD NOT CHECK`) zolang `lighthouse` ontbreekt of het subcommando niet kent.

De timer en de unit horen bij de host-deploy, net als die van de triage, en staan niet in de repo.
Dit is het voorbeeld. De unit heeft twee repo-specifieke waarden, `WorkingDirectory` en de URL; de
rest is per host gelijk.

```ini
# ~/.config/systemd/user/lighthouse-checkpoint-push.service
[Unit]
Description=Lighthouse: checkpoints gescand pushen

[Service]
Type=oneshot
WorkingDirectory=%h/repositories/lighthouse
EnvironmentFile=%h/.config/lighthouse/checkpoint-push.env
Environment=PATH=%h/.local/bin:%h/go/bin:/usr/local/bin:/usr/bin:/bin
Environment=GIT_TERMINAL_PROMPT=0
ExecStart=%h/.local/bin/lighthouse checkpoint-scan push --report-rss https://github.com/CorneeldH/lighthouse-checkpoints.git
TimeoutStartSec=30min
```

```ini
# ~/.config/systemd/user/lighthouse-checkpoint-push.timer
[Unit]
Description=Lighthouse: checkpoints elk uur gescand pushen

[Timer]
OnCalendar=hourly
RandomizedDelaySec=5min
Persistent=true

[Install]
WantedBy=timers.target
```

- `--user`: de unit draait onder het account dat de checkout en het token heeft.
- `WorkingDirectory`: de hoofdcheckout, op `main`. `push` draait de binary (`lighthouse checkpoint-scan`) en de pre-push-hook
  van die checkout, zie [De eerste push: `push`](#de-eerste-push-push); een checkout op een
  oudere branch draait oudere code.
- `EnvironmentFile`: een bestand met `GH_TOKEN` (`chmod 600`). Maak een fine-grained token met
  alleen *Contents: write* op `lighthouse-checkpoints`; lekt het, dan is de schade daartoe
  beperkt. Niet de keyring: `gh` leest daar zijn token uit, en die is in een user-service zonder
  ingelogde desktop op slot. `gh auth git-credential` geeft `GH_TOKEN` voorrang.
- `Environment=PATH`: systemd geeft een user-unit een kaal `PATH`. `gitleaks` (de gepinde versie,
  zie [De gitleaks-pin](#de-gitleaks-pin)) staat in `~/.local/bin` en `lighthouse` ook; de pre-push-hook die `git push` draait, vindt
  `lighthouse` alleen zo; `git`, `systemctl`, `systemd-run` en `choom` in `/usr/bin`. Ontbreekt een van
  die laatste drie, dan draait de scan zonder geheugenplafond (`no memory ceiling`).
- `GIT_TERMINAL_PROMPT=0`: bij een ontbrekend token faalt `git push` met exitcode 2, in plaats
  van op een prompt te wachten die niemand beantwoordt.
- `ExecStart`: een absoluut pad naar `lighthouse` (`%h/.local/bin`, zoals `install.md`); dat
  is ook de enige plek waar de unit de binary zoekt. `--report-rss` zet de piek-RSS per batch in de
  journal.
- Geen `SuccessExitStatus`: exitcode 1 (er zijn vuile refs vastgehouden) zet de unit op
  `failed`, net als exitcode 2 (niets of niet alles gepusht) en exitcode 3 (`COULD NOT CHECK`, een fout van
  de tool). Een vastgehouden ref vraagt een mens. `systemctl --user --failed` toont hem;
  `status=1/FAILURE` is vastgehouden, `status=2` is dat de push geblokkeerd of op het geheugenplafond afgebroken werd
  of een brok niet landde, `status=3` is dat de scan of de push niet kon. Zolang de ref niet is vrijgegeven (zie
  [Een vuile checkpoint vrijgeven](#een-vuile-checkpoint-vrijgeven)) faalt elke run opnieuw,
  dus het signaal dooft niet uit.
- `TimeoutStartSec`: een eerste run zonder ledger scant alles. 30 minuten ligt ruim boven de
  gemeten duur in [De begrensde volledige scan](#de-begrensde-volledige-scan).
- `OnCalendar=hourly`, `Persistent=true`, `RandomizedDelaySec=5min`: de ledger maakt een run
  zonder nieuwe blobs goedkoop, dus een uur is betaalbaar en begrenst hoe lang een checkpoint
  alleen lokaal staat. `Persistent` haalt een gemiste run in na suspend; de vertraging spreidt
  de run weg van het hele uur.

Controleren:

```
systemctl --user enable --now lighthouse-checkpoint-push.timer
systemctl --user start lighthouse-checkpoint-push.service   # een run nu
journalctl --user -u lighthouse-checkpoint-push.service -n 50
systemctl --user --failed
```

Start een handmatige run met `systemctl --user start`, niet met de binary, zodat nooit twee
pushes tegelijk lopen. Wil je een melding bij een mislukte run, hang dan een eigen unit aan
`OnFailure=`; dat is host-keuze en niet nodig voor het signaal.

## De begrensde volledige scan

Een expliciete herscan zonder ledger (die wel wordt bijgewerkt), met piek-RSS per batch:

```
lighthouse checkpoint-scan scan --full --keep-going --remote <naam> \
  $(git for-each-ref --format='%(refname)=%(objectname)' refs/entire/)
```

`<naam>` is een remote die de checkpoint-remote is of ernaar verwijst; zijn remote-tracking refs
sluiten alleen iets uit als hij naar zijn enige fetch-URL pusht. `scan` neemt altijd
`<ref>=<sha>`-argumenten. `--keep-going` stopt niet bij het findings-plafond. Draai dit nooit met
een kale `gitleaks git` over `refs/entire/*`.

## Kosten van een volledige scan

Gemeten op 2026-11-01 op de always-on host, gitleaks 8.30.1, `.gitleaks.toml` met de allowlist van
de beta-headers, standaardlimieten (`scan_memory_max = "2G"`, `scan_cpu_quota = "200%"`). Het zijn
de cijfers van de tweede meting, na de reviewfixes (newline vooraan, scan in de blobmap, bytetelling).
Een tweede meting na die fixes zag één vuile blob meer dan de eerste en niets minder.

| Maat | Waarde |
|---|---|
| Refs onder `refs/entire/*` | 2671 |
| Unieke blobs | 8593, 582 MiB (ca. 0,61 GB) |
| Batches | 10 (negen van 57-64 MB, de laatste 19 MB) |
| Totale duur | 28,0 s (exit 1: bevindingen) |
| Piek-RSS per batch (gitleaks) | 106, 102, 94, 93, 89, 85, 84, 75, 73, 72 MB |
| Piek-RSS over de hele run | 108 MB |
| Swap | vlak, geen plafond geraakt |
| Findings | 470 over de 10 batches (11, 89, 72, 81, 90, 30, 51, 31, 15, 0); geen batch boven het plafond van 200 |

Na de run kende de ledger 8447 schone blobs; 146 blobs hebben dus een finding. Het rapport telde
1622 regels over 1496 verschillende refs: `generic-api-key` 1596, `aws-access-token` 26. Per ref:

- 1409 refs hadden alleen `turnAttributionKey` (een UUID van entire);
- 43 refs hadden alleen de beta-header;
- 31 refs hadden beide;
- 13 refs uit één sessie hadden de testwaarden uit de `.gitleaks.toml` van een andere repo.

De beta-header-matches waren geen andere header. gitleaks knipt een match af op een chunkgrens, aan
het begin of aan het eind. De allowlist vroeg de hele header en miste die stukken. Na beoordeling
door de gebruiker dekken de allowlists elk afgeknipt stuk van de header en van `turnAttributionKey`,
plus de exacte testwaarden. Een derde volledige scan op 2026-11-02 vond toen 0 findings in alle 10
batches (29,6 s, piek-RSS 107 MB, swap vlak).

Tegen de constanten: een batch van 64 MB kost ca. 100 MB RSS, ver onder het plafond van 2G. De
hele set (582 MiB) ligt boven de 256 MB-grens van de hook, dus de eerste push na deze import loopt
via `lighthouse checkpoint-scan push`, zoals bedoeld. Het findings-plafond (200) is niet bereikt. De
constanten 64 MB, 256 MB en 200 houden stand.

De opdracht, met een `--remote` die niet bestaat zodat niets wordt uitgesloten:

```
/usr/bin/time -v lighthouse checkpoint-scan scan --full --keep-going --remote ckpt-probe \
  $(git for-each-ref --format='%(refname)=%(objectname)' refs/entire/)
```

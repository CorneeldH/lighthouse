# Pins: wat lighthouse overneemt en of het nog klopt

Lighthouse neemt dingen over van andere repositories en tools. Een **pin** legt vast van welke
versie dat is, zodat achterstand zichtbaar is en een update een reviewbare diff wordt. Dit
document beschrijft de vier soorten pins, de meting (`lighthouse pins check`), het lokale signaal
bij `lighthouse init`, de wekelijkse lane en hoe je een pin ophoogt.

## Wat een pin is

| Soort | Wat | Waar de pin staat | Sleutel |
|---|---|---|---|
| skill | een skillmap onder `pack/*/skills/` die van elders komt | frontmatter van `SKILL.md`: `metadata.origin` (`extended` of `external`), `upstream`, `upstream-commit` (volledige SHA, tussen aanhalingstekens) en `upstream-path`, verplicht zodra `upstream` gezet is (ook bij `extended`) | de skillmap relatief aan `pack/`, bijvoorbeeld `core/skills/test-standard` |
| bestand | een overgenomen bestand in `pack/` | een `[[file]]`-entry in [`pack/SOURCES.toml`](../pack/SOURCES.toml) met `source_repo`, `source_sha` en `source_path` | het `path` uit `SOURCES.toml` |
| plugin | een Claude Code-plugin waar lighthouse op rekent | `[pins.<naam>]` in [`lighthouse.toml`](../lighthouse.toml) met `kind = "plugin"`, `repo` en `version`, optioneel `integration_check` | de naam in `[pins.<naam>]` |
| tool | een commando op het pad, zoals `roborev` of `codex` | `[pins.<naam>]` met `kind = "tool"`, `repo`, `version` en optioneel `command`, `version_args`, `tag_prefix` en `integration_check` | de naam in `[pins.<naam>]` |

Skillpins staan alleen onder `pack/*/skills/`, nooit onder `.claude/skills/` of `.agents/skills/`:
dat zijn de geïnstalleerde kopieën. De varianten `claude/` en `agents/` van één skillmap vormen
één pin. Een `pin = "<sleutel>"`-entry in `SOURCES.toml` hoort bij die skillpin en telt niet
dubbel. Welke velden een skill moet dragen, staat in
[`pack/core/skills/place-instruction/SKILL.md`](../pack/core/skills/place-instruction/SKILL.md).

Voorbeeld van een plugin- en een toolpin:

```toml
[pins.superpowers]
kind = "plugin"
repo = "obra/superpowers"
version = "7.0.2"

[pins.codex]
kind = "tool"
repo = "openai/codex"
version = "0.157.0"
tag_prefix = "rust-v"   # standaard "v"
```

Een tool kan een binary zijn die zijn versie alleen via ldflags kent: `gremlins` (mutatiemeting, #620) staat niet
in `go.mod` en wordt niet gebundeld. Een kale `go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.10.2`
geeft versie `dev`, dus installeer de release-binary: download de asset voor je platform van de gepinde versie van de
GitHub-release, controleer hem tegen `checksums.txt` en zet `gremlins` op het pad. `gremlins --version` toont dan
`gremlins version 0.10.2 linux/amd64`, en de pin heeft `version_args = ["--version"]`.

`integration_check = true` is een optionele schakelaar, alleen voor plugin- en toolpins (standaard
uit). Hij laat de lane bij de draft-PR van een bump ook een issue openen dat vraagt het pack na te
lopen; zie [Geen dubbel werk](#geen-dubbel-werk) en
[Een pin-integratie nalopen](#een-pin-integratie-nalopen). Het is een echte boolean: `"ja"` maakt
de pin een `error`. In `lighthouse.toml` staat hij aan voor `superpowers`:

```toml
[pins.superpowers]
kind = "plugin"
repo = "obra/superpowers"
version = "7.1.0"
integration_check = true
```

Een lighthouse.toml zonder `[pins]` heeft geen plugin- of toolpins. Een pin zonder `version` is
een `error`.

## Licentie en onderhoud van een gepind gereedschap

Een tool die lighthouse niet bundelt maar wel voorschrijft, wordt vóór de pin getoetst op licentie
en onderhoud. De toets staat hier, met de datum, zodat een latere bump kan zien wat is gecontroleerd.

| Tool | Licentie | Onderhoud | Getoetst |
|---|---|---|---|
| `gremlins` (`go-gremlins/gremlins`, #620) | Apache-2.0 (`LICENSE` in de repo; GitHub-API `license.spdx_id`) | actief: niet gearchiveerd, laatste commit 2026-12-26, vier releases in december 2026 (v0.9.2 tot en met v0.10.2, de gepinde versie van 2026-12-24) | 2026-12-26 |

Apache-2.0 laat gebruik als los gereedschap toe. Lighthouse linkt gremlins niet en levert hem niet mee:
het is een binary die de ontwikkelaar of CI zelf installeert, dus er komt geen licentieplicht in
de lighthouse-distributie. Zakt het onderhoud weg (geen release of commit in zes maanden, of de repo
wordt gearchiveerd), dan toetst de wekelijkse lane dat niet zelf: zie dan opnieuw dit overzicht
bij de eerstvolgende bump van de pin.

## Meten: `lighthouse pins check`

```text
lighthouse pins check [--upstream] [--local] [--json]
```

Het commando draait in een git-repository en leest `lighthouse.toml` en `pack/` van die root.

| Vlag | Betekenis |
|---|---|
| `--upstream` | meet tegen upstream (netwerk) |
| `--local` | meet tegen wat hier is geïnstalleerd; pins met een `version_url` doen daarvoor toch een GET |
| `--json` | JSON in plaats van tekst |

Zonder `--upstream` en `--local` lopen beide.

**Wat elke soort meet.**

- Skill en bestand: alleen `upstream`. Is de HEAD van de remote nog dezelfde commit als de pin,
  of is het pad sindsdien gewijzigd? De meting haalt een kale partial clone
  (`--filter=blob:none`) en voert geen upstream-code uit: geen checkout, geen hooks, geen
  submodules. De default branch is de `HEAD` van de remote, geen vaste naam.
- Plugin en tool, `upstream`: de nieuwste release van `repo`, vergeleken met `version`. Alleen
  releases zonder draft en prerelease tellen, met een tag van `tag_prefix` plus een semver.
- Plugin, `lokaal`: de versie in Claude Codes `installed_plugins.json`, voor deze werkmap.
- Tool, `lokaal`: de uitvoer van `<command> <version_args>` (met een time-out van 10 seconden).
- Tool met `version_url` (agentsview): `pins check` leest de versie uit een HTTP-antwoord op die URL (`/api/v1/version`) in plaats van uit een commando; init en de lane meten haar niet.
  De volgorde: `[agentsview] url` in `host.toml` (met `enabled` niet `false`) gaat vóór de `version_url` in `lighthouse.toml`; `pins check` meet dan op die URL plus het pad van `version_url`. Zonder `[agentsview]` geldt `version_url`. Met `enabled = false` meet `pins check` de pin niet en meldt de regel dat agentsview op deze host uit staat (geen `error`). Een `error`-regel noemt de gebruikte URL en de bron (`host.toml` of `lighthouse.toml`). Waar agentsview luistert is een eigenschap van de machine, daarom staat het adres in `host.toml` en niet in de gecommitte `lighthouse.toml`.

**Statussen.** `current`, `behind` en `error`. Alleen de lokale meting kent ook `ahead`: hier
is een nieuwere versie geïnstalleerd dan de pin. Een pin die niet te meten is, is altijd `error`,
nooit `current`. De uitslagen van `upstream` en `lokaal` worden nooit samengevoegd.

**Uitvoer.** Eén regel per pin per meting, op volgorde van sleutel:

```text
<sleutel> upstream <status> <detail>
<sleutel> lokaal <status> <detail>
```

Met `--json` volgt één array met per pin `key`, `kind` en `upstream` en `local`, elk met
`status` en `detail`. Een meting die niet liep of niet van toepassing is, ontbreekt.

**Exitcode.** 1 zodra één uitslag `error` is, anders 0. `behind` en `ahead` zijn geen fout.

## Het lokale signaal bij `lighthouse init`

`lighthouse init` meet de plugin- en toolpins lokaal (zonder netwerk) en meldt elke afwijking
op **stderr**:

```text
pins: local installation differs from lighthouse.toml:
<sleutel> lokaal behind <detail>
```

De melding stopt niets. Exitcode en stdout blijven gelijk, dus `init --upgrade` zonder
wijzigingen schrijft nog steeds precies `No changes.` op stdout. De controller (tick, dispatch)
doet niets met pins.

## De lane: wekelijks, nooit mergen

`lighthouse pins lane` meet elke pin tegen upstream en schrijft wat de uitslag vraagt. De workflow
[`.github/workflows/pins.yml`](../.github/workflows/pins.yml) start de lane elke maandag om
05:17 UTC en op verzoek (`workflow_dispatch`), alleen vanaf de default branch. De lane roept
nooit een merge aan.

| Uitslag | Wat de lane schrijft |
|---|---|
| skill of bestand achter, 3-way-merge schoon | een **draft-PR** op de rollende branch `pins/<sleutel>`, titel `pins: <sleutel> volgt upstream` |
| skill of bestand achter, merge conflicteert (of raakt `.github/workflows/`) | een **issue**, titel `pins: <sleutel> botst met upstream` |
| plugin of tool achter | een **draft-PR** op de rollende branch `pins/<naam>`, titel `pins: <naam> <versie> naar <doelversie>` |
| pin niet te meten | een **issue**, titel `pins: <sleutel> is niet te meten`; de run eindigt rood |

De draft-PR heeft een body die met `No issue:` begint, heeft geen `Closes`, geen board-item en
geen milestone. Hij bevat een diffstat, de upstream-commits en een vergelijklink. De branch
bevat één commit van `github-actions[bot]` die de wijziging overneemt, `upstream-commit` (of
`source_sha`) ophoogt naar de doelcommit, `pack/SOURCES.toml` bijwerkt, een fragment in
`changelog.d/` schrijft en `init --upgrade` draait zodat de geïnstalleerde kopieën volgen. De
lane werkt de branch bij zodra de doelcommit verandert, ook na een eerdere half mislukte run; er
komt nooit een tweede PR.

De draft-PR van een plugin of tool heeft dezelfde vorm, maar zonder diffstat, met één commit die `version` in
`[pins.<naam>]` van `lighthouse.toml` ophoogt. Zijn body noemt de releasenotes, de vergelijklink
en een vinkje voor de lokale proef. Een open behind-issue van dezelfde pin uit een eerdere
laneversie sluit de lane na de nieuwe PR, met een verwijzing naar die PR.

Heeft de pin `integration_check = true`, dan opent de lane naast die draft-PR ook één
**integratiecontrole-issue**, titel `pins: <naam> <van> naar <naar> nalopen`. Het vraagt het pack
na te lopen op wat de nieuwe versie raakt; de body noemt de PR, de vier stappen uit
[Een pin-integratie nalopen](#een-pin-integratie-nalopen), de vergelijklink en de releasenotes in
een afgeschermd codeblok. Het issue krijgt geen label, geen milestone en geen board-item, en geen
`Closes`: het blokkeert de merge niet. Het spoor draait alleen als er een open PR is.

De **doelcommit** van een skill- of bestandspin is de nieuwste upstream-commit die het gepinde pad
raakte, niet de HEAD van upstream. De meting vergelijkt de boom van het pad bij de pin met die
bij HEAD, en die is bij de doelcommit dezelfde; een pin op de doelcommit meet dus `current`. Een
upstream-commit die het pad niet raakt, verandert de doelcommit niet: de lane werkt dan geen PR
bij, forceert geen branch en maakt geen item opnieuw. De PR- en issue-body noemen de doelcommit
(`Doelcommit:`).

Upstream-tekst (releasenotes, commitberichten) staat in een body altijd in een afgeschermd
codeblok, zodat er geen vermeldingen, issueverwijzingen of sluitwoorden uit werken. Lange
teksten worden afgekapt met een verwijzing naar de vergelijklink.

### Geen dubbel werk

Per pin loopt de lane op drie sporen. Elk spoor heeft hoogstens één open item.

De lane herkent haar items aan een marker in de body (`<!-- lighthouse-pin: … -->`). De repository
is openbaar, dus iedereen kan een issue met zo'n marker openen. Daarom telt alleen een item van
`[ci] bot_login` uit `lighthouse.toml` als item van de lane; een item met een marker van een
ander account bestaat voor de lane niet: ze werkt het niet bij, sluit het niet en laat er geen
release door verstommen. Zonder `bot_login` telt elke auteur.

- **Achterstandspoor**: draft-PR of conflict-issue (een behind-issue alleen als overblijfsel van
  een eerdere laneversie). Staat er al een open item van
  dezelfde soort, dan werkt de lane het bij als de doelversie veranderd is, en laat het anders
  met rust. Past het open item niet meer (een conflict dat een schone merge werd), dan sluit de
  lane het en maakt een nieuw item.
- **Foutspoor**: het issue voor een pin die niet te meten is. Wordt de pin weer meetbaar, dan
  sluit de lane dat issue zelf.
- **Controlespoor**: het integratiecontrole-issue van een plugin- of toolpin met
  `integration_check = true`, met een eigen marker
  (`<!-- lighthouse-pin-check: <sleutel> <van> <naar> -->`, geen overlap met de marker hierboven).
  Hoogstens één open issue per pin. Komt er een nieuwere doelversie terwijl het openstaat, dan
  werkt de lane titel en body bij naar het bereik `van`…`naar`: `van` blijft de versie waar de
  controle begon, `naar` volgt de PR. Sluit jij het issue voor een doelversie, dan maakt de lane
  voor die doelversie geen nieuw; de lane sluit het zelf nooit. Het spoor draait alleen bij een
  open PR: sloot jij de PR voor deze doelversie, dan komt er geen issue, en een open issue blijft
  ongemoeid als de PR wegvalt. Een issue met onze marker van een ander account dan `bot_login`
  bestaat voor de lane niet. De PR-body begint met `Refs #<issue>`; zet je `integration_check`
  aan voor een pin met al een open PR, dan herschrijft de lane die PR-body eenmalig om die regel
  toe te voegen (behalve bij een PR met vreemde commits, zie hieronder). Begint de eerste regel
  van de PR-body niet meer met `Refs #<issue>`, ook nadat iemand die regel met de hand wijzigde,
  dan herschrijft de lane de hele body; wat iemand in de body veranderde, zoals een aangevinkt
  vakje, gaat daarbij verloren.
- Sluit jij een item voor een bepaalde doelversie (PR of issue; voor een plugin of tool de PR, of een behind-issue uit een eerdere laneversie),
  zonder dat de lane het deed,
  dan maakt de lane voor die doelversie geen nieuw item. Pas bij een nieuwere versie komt er
  weer een. Zo is "dit nemen we bewust niet over" een geldig antwoord.
- Een open item blijft staan als de pin intussen weer `current` is: dat sluit jij.
- Een open draft-PR waarvan de branch een commit van iemand anders bevat, werkt de lane niet
  bij: geen push, geen nieuwe body. De run blijft groen en het logboek noemt de PR. Heeft de pin
  `integration_check`, dan krijgt die PR toch zijn integratiecontrole-issue, voor de doelversie
  van de PR zelf; het issue noemt de PR, maar de PR-body krijgt geen `Refs` naar het issue.
- Een pin die faalt stopt de andere pins niet. Het commando eindigt met exit 1 en noemt per
  mislukte pin de oorzaak.

### Eenmalig: de rechten van de GitHub App

De lane schrijft met de GitHub App uit `[ci]` in `lighthouse.toml`. Hoe je die App maakt, installeert
en in `lighthouse.toml` noemt, staat in [install.md](install.md#opt-in-the-unblock-lane). De pins-lane
vraagt meer rechten dan de unblock-lane: de workflow vraagt een token met `contents`,
`pull-requests` en `issues` op write; `GITHUB_TOKEN` krijgt niets. Controleer vóór de eerste echte
run met de hand, want de workflow kan dit niet voor zichzelf nagaan:

1. De App heeft in de installatie voor deze repository `Contents` en `Pull requests` op *Read and
   write*, naast `Issues` uit install.md.
2. Een push naar `pins/*` mag: geen branch-ruleset of beveiligde-branchregel blokkeert de
   App voor `pins/*`.
3. Start de workflow één keer met `workflow_dispatch` en lees het logboek: een weigering van de
   push komt als `error`-issue voor de betreffende pin terug.

De App heeft de `workflows`-permissie niet; een wijziging die `.github/workflows/` raakt wordt
daarom een conflict-issue, geen PR.

## Een pin ophogen

### Skill of bestand: een draft-PR van de lane

1. Open de draft-PR `pins: <sleutel> volgt upstream`. Lees de diffstat en de upstream-commits en
   open de vergelijklink bij twijfel.
2. Lees de diff zelf. De lane heeft de upstream-wijziging 3-way gemerged met onze lokale
   aanpassingen; of die samen nog kloppen, beoordeelt alleen jij.
3. Pas aan op de branch `pins/<sleutel>` waar nodig, met nieuwe commits. Werk je lokaal, haal
   dan eerst de branch binnen. Een commit van iemand anders dan `github-actions[bot]` op de
   branch stopt de lane: ze werkt branch en PR niet meer bij (ook niet bij een nieuwe
   doelcommit) en laat ze met rust tot jij de PR merget of sluit. Het logboek van de run meldt
   dat. Een branch zonder open PR is van de lane en wordt bij een nieuwe PR overschreven.
4. Zet de PR op *ready for review*, laat CI groen worden en merge hem zelf. De lane merget
   nooit.
5. Wil je het niet overnemen: sluit de PR. Voor die doelcommit komt er dan geen nieuwe; pas een
   nieuwe upstream-commit op het pad geeft weer een PR.

**Bij een conflict** (issue `pins: <sleutel> botst met upstream`): neem de wijziging met de hand
over in een gewone branch en PR. Zet daarbij `upstream-commit` (skill) of `source_sha` (bestand)
op de doelcommit die het issue noemt (`Doelcommit:`): de nieuwste upstream-commit die het pad
raakte, de bovenste in de lijst met upstream-commits. Niet op de HEAD van upstream en niet op wat
je toevallig lokaal hebt. Zonder die stap meet de volgende run dezelfde achterstand
opnieuw. Werk `pack/SOURCES.toml` bij als er bestanden bijkwamen of verdwenen, draai
`go run ./cmd/lighthouse init --upgrade` en voeg een fragment toe aan `changelog.d/`.

### Plugin of tool: een draft-PR

1. Open de draft-PR `pins: <naam> <versie> naar <doelversie>` en lees de releasenotes in de body.
   De nieuwste releases staan er, de oudste ontbrekende kun je via de vergelijklink zien.
2. Probeer de nieuwe versie lokaal: installeer hem en draai wat erop leunt (bij een tool
   `<command> <version_args>`, daarna de stappen die ervan afhangen). Vink het vakje in de body af.
3. Zet de PR op *ready for review*, laat CI groen worden en merge hem zelf. De lane merget nooit;
   na de merge meet de volgende run `current`.
4. Past de nieuwe versie niet, sluit de PR dan met een reden. Voor die versie komt er niets meer;
   pas een nieuwere release geeft weer een PR.

Een tussenversie kun je op de branch `pins/<naam>` zetten door `version` aan te passen; een
commit van iemand anders dan `github-actions[bot]` stopt de lane daar, zoals bij een skill. Er is
geen issue meer dat een `Closes` kan verstommen, maar een gemergde PR telt voor de lane als een
gesloten item van zijn doelversie: zet je een tussenversie op de branch en merge je die, dan blijft
de lane voor die doelversie stil en komt de nieuwste release pas bij een nieuwere release weer langs.

### Controle achteraf

```text
go run ./cmd/lighthouse pins check
```

Alles op `current` (en lokaal `current` of `ahead`) betekent dat de pin klopt.

## Een pin-integratie nalopen

Het integratiecontrole-issue (`pins: <naam> <van> naar <naar> nalopen`) vraagt je na te gaan wat
een nieuwe versie van een plugin of tool voor het pack betekent. Het is een controle op de
inhoud van de release, niet op of lighthouse nog bouwt. Doe het bij voorkeur vóór je de PR
merget; het issue blokkeert de merge niet. Vier stappen:

1. **Leg de releasenotes naast het pack.** Wat voegt de nieuwe versie toe, wijzigt of
   verwijdert ze? Lees het bereik `van`…`naar`: bij een achterstand van meerdere versies is dat
   meer dan één release (de vergelijklink in het issue toont het volledige verschil).
2. **Zoek in het pack naar wat daarop leunt of ermee overlapt.** Zoek in `pack/*/skills/`,
   `pack/*/agents/`, `pack/*/hooks/` en `docs/` naar de namen en gedragingen uit de releasenotes.
   Bij `superpowers` zoek je op `superpowers:<skill>` en op aannames over paden, commits,
   branches, worktrees en de PR-body.
3. **Deel elke bevinding in.** *Tegenspraak*: het pack gaat uit van gedrag dat de nieuwe versie
   verandert of schrapt, dus het pack moet aangepast. *Dubbel*: het pack doet nu iets wat de
   plugin zelf ook doet, geen conflict maar eventueel op te schonen. *Geen effect*: raakt het
   pack niet. Leg bij elke bevinding het bestand en de regel vast aan beide kanten: waar
   het pack ernaar verwijst, en waar de releasenotes het beschrijven.
4. **Uitkomst.** Maak voor elke tegenspraak een vervolgissue. Zijn er geen tegenspraken, zet dan
   een comment "geen actie" met de tabel van bevindingen. Sluit daarna het issue zelf: de lane
   doet dat nooit.

Voorbeeld van de tabel:

| Indeling | Pack (bestand:regel) | Releasenotes | Actie |
|---|---|---|---|
| tegenspraak | `pack/core/skills/x/SKILL.md:42` | "worktrees worden niet meer aangemaakt" | vervolgissue |
| dubbel | `pack/core/skills/y/SKILL.md:10` | "nieuwe skill `superpowers:y`" | opschonen overwegen |
| geen effect | n.v.t. | "interne refactor" | geen |

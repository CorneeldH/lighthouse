# Gevoelige verwijzingen

`lighthouse sensitive-refs check` meldt verwijzingen naar concrete partijen, machines en
accounts in getrackte bestanden: patronen uit `.sensitive-refs.toml` in de repo-root (via
gitleaks) en namen uit een lijst buiten de repo. Het component `sensitive-refs` staat op elk
niveau uit; de stand komt in [levels.md](levels.md). Zet het aan onder `[components]` in
`lighthouse.toml`.

## Wat het controleert

**Patronen.** `.sensitive-refs.toml` is een gitleaks-config, in de repo-root. `init` zaait hem
eenmalig als `sensitive-refs` aan staat en de repo er nog geen heeft; een bestaand bestand is van
het project en wordt nooit overschreven. De config gebruikt geen `useDefault`: alleen de eigen
regels vuren, geen geheimregel van gitleaks. De seed bevat drie regels:

| Regel-id | Vindt |
|---|---|
| `ipv4` | een IPv4-adres; toegestaan zijn de documentatiebereiken van RFC 5737 (`192.0.2.x`, `198.51.100.x`, `203.0.113.x`) en loopback (`127.x.x.x`) |
| `tailnet-name` | een machinenaam op een tailnet (`....ts.net`) |
| `home-path` | een thuismap met accountnaam (`/home/<naam>`) aan het begin of na een teken dat geen pad voortzet; een map `home` midden in een pad (`app/home/page.tsx`) telt niet |

De IPv4-regel meldt ook een versienummer met vier delen zoals `1.2.3.4`: het is een patroon, geen
oordeel. Zet zo'n plek in de allowlist van de regel of laat er `gitleaks:allow` op staan. Het
bestand moet zichzelf niet vlaggen; de seed bevat daarom geen waarde die een regel treft.

`[sensitive_refs] paths` in `lighthouse.toml` (standaard `["."]`) bepaalt welke getrackte paden
meetellen. Een lege lijst (`paths = []`) geeft `COULD NOT CHECK`: zonder pad zou `git ls-files` alles
noemen.

**Namen.** De lijst staat niet in de repo: `<hostDir>/sensitive-refs/<owner>__<repo>.txt`, met
`<hostDir>` de map van `host.toml` en `<owner>/<repo>` uit `forge.repo` van `lighthouse.toml`.
Eén regel per naam, in de vorm `soort: naam` (bijvoorbeeld `client: Acme`); lege regels en regels
met `#` tellen niet. Een naam in de inhoud telt als heel woord, hoofdletterongevoelig. Een
verkeerde regel geeft `COULD NOT CHECK` met het regelnummer, nooit de regel.

In CI bestaat het bestand niet: daar leest de check het secret `LIGHTHOUSE_SENSITIVE_REFS` (zelfde
vorm). Bestaat het bestand wel, dan wint het van het secret.

## Wat de uitvoer toont

Per treffer één regel `pad:regel: soort`, nooit de waarde of de regel zelf. Bevat het pad een
naam uit de lijst (in de bestandsnaam of in een map), dan staat er `(path hidden)` in plaats van
het pad, op elke treffer in dat bestand, patroontreffers incluis. Een treffer op het pad zelf
heeft regel `0`: `(path hidden):0: client` betekent dat een naam in het pad staat. Een voorbeeld:
`src/a.go:12: ipv4` of `(path hidden):7: person`.

Het pad wordt verborgen zodra de naam er ergens in staat, hoofdletterongevoelig en als deel van
een woord (`acme_contract.md`, `AcmeReport.md`). Dat kan te veel verbergen (een naam als `Ari`
verbergt ook `variables.go`); in de inhoud telt alleen een heel woord.

Het commando schrijft zelf niets naar de state-map (levellog, telemetrie, run-bestanden). Een test
(`TestCheck_NoValueInStateDirOrTelemetry`) bewijst dat daar geen waarde, pad of regel belandt, ook
niet bij een treffer in de bestandsnaam.

Paden die een patroon bevatten worden ook verborgen: lighthouse past de `regex` van elke
`[[rules]]` uit `.sensitive-refs.toml` (als Go-regexp) toe op het relatieve pad, en allowlists
tellen daar niet mee. Zo'n pad geeft ook zelf een treffer op regel `0`, met het regel-id als soort:
`hosts/box.tail1234.ts.net.md` wordt `(path hidden):0: tailnet-name`. Compileert de regex van een
regel niet in Go, dan geeft de check `COULD NOT CHECK` met het regel-id, zonder de regex.

## Wat gitleaks laat vallen

Gitleaks 8.30.1 leest altijd `.gitleaksignore` in de repo-root, ook als `--gitleaks-ignore-path`
elders naar wijst. Staat daarin een regel voor een regel-id uit `.sensitive-refs.toml`, dan
weigert lighthouse te scannen (COULD NOT CHECK, met regelnummer en regel-id): zo'n regel zou een
treffer stil laten verdwijnen. Regels voor andere regel-id's (de secret-scan) mogen blijven. Een
`.gitleaksignore` in de huidige map telt niet: lighthouse wijst `--gitleaks-ignore-path` naar een lege
map. Het bestand in de repo-root wordt geweigerd bij een regel voor een eigen regel-id en anders gewoon gelezen.

Een commentaar `gitleaks:allow` op de regel zelf laat de treffer wel vallen; dat blijft zo, en is
in de diff zichtbaar. De weigering geldt voor de regels van `.sensitive-refs.toml` zelf; regel-id's die
via gitleaks `[extend]` binnenkomen, vallen er niet onder.

## Exitcodes

| Code | Betekenis |
|---|---|
| 0 | schoon; ook met `--pre-push` als het component niet aan staat |
| 1 | minstens één treffer |
| 3 | `COULD NOT CHECK`: de check kon niet draaien, en een check die niet draait slaagt nooit |

`COULD NOT CHECK` komt o.a. bij een ontbrekende of lege lijst (met de plek waar de lijst hoort), een
ontbrekende of ongeldige `.sensitive-refs.toml`, gitleaks die ontbreekt of een andere versie dan
de pin heeft, een onleesbare `.gitleaksignore`, een `forge.repo` dat in `lighthouse.toml` ontbreekt, een onleesbare
`lighthouse.toml` of `[sensitive_refs] paths`, een lege `[sensitive_refs] paths`, een aanroep buiten een werkmap van git en een scan of
`git ls-files` die faalt.

## In de pre-push-hook en in CI

**Pre-push.** Het blok in `.git/hooks/pre-push` (zie [secret-scan.md](secret-scan.md)) roept
`lighthouse sensitive-refs check --pre-push` aan, maar alleen als de stand van `sensitive-refs`
met naam op `on` staat: `init` laat de aanroep anders uit het blok weg. De check kijkt naar de
werkmap, niet naar de refs die gepusht worden. Een binary die het commando niet kent geeft in de
hook `COULD NOT CHECK` met de hint dat lighthouse te oud is, en de push wordt geweigerd.

**CI.** `init` installeert de workflow `sensitive-refs.yml` (in de repo als
`.github/workflows/lighthouse-sensitive-refs.yml`) alleen als het component aan staat. De job
haalt de gitleaks-pin op en draait `lighthouse sensitive-refs check`, met het secret
`LIGHTHOUSE_SENSITIVE_REFS` alleen als omgeving van die ene stap, zodat de lijst nooit in het log
komt. Een PR uit een fork krijgt geen secrets, en een PR van Dependabot ook niet: dan ontbreekt de
lijst, geeft de check exit 3 en is de job rood, nooit overgeslagen. Voor Dependabot moet het
secret daarnaast als Dependabot-secret bestaan om de lijst te zien.

## Schrijfacties naar de forge

Het derde moment, naast de scan en de pre-push-hook: wat lighthouse naar de forge schrijft. Staat
het component met naam op `on` in `components.toml` (een stand die het alleen afleidt telt niet),
dan gaat elke schrijfactie met vrije tekst eerst langs dezelfde patronen en namen als de scan. Bij
een treffer vertrekt er **geen verzoek**: de forge krijgt niets, ook geen leesverzoek erna. De
weigering zit in de decorator `forge.Guard` om de forge (`forge.Open`), dus ze geldt voor
`lighthouse forge` (issue, comment, PR, API), voor `post-artefact` en voor wat de controller zelf
post. Staat het component uit, dan verandert er niets: geen lijst gelezen, geen verzoek anders.

Wat wordt gecontroleerd is de tekst die meegaat: titel, body, commentaar, labelnaam, mijlpaal en
bij `lighthouse forge api` de waarde van elk veld, ook de inhoud van een getypeerd `@bestand`
(bekende grens: het bestand wordt twee keer gelezen, één keer door de check en één keer voor het
verzoek, en kan er tussen die twee veranderen). Niet gecontroleerd: een veld dat alleen een getal,
sha, branch of optienaam is (zoals de branchnaam `Head` van een nieuwe PR), het veld `Severity`
van een advisory, en `RemoveLabels` van een `EditIssue`. Een lege sluitcomment is geen tekst. Welke methode onder welke lijst valt, staat in
[core.md](architecture/core.md).

**Protocolcomments.** De comments van de controller (🤖 Gestart, Teruggegeven) dragen paden die
bij het protocol horen. Alleen daar slaat de patroon-check een regel over:

| Regel | Overgeslagen als |
|---|---|
| `worktree:` en `anchor:` | de waarde één pad zonder witruimte onder de worktree-root van de repo is, of precies een vrijgestelde waarde (de werkplek van de run) |
| `transcript:` | de waarde precies een vrijgestelde waarde is |
| `command:` van de Gestart bij een handoff | de waarde precies een vrijgestelde waarde is: het pad van de handoff in de werkplek |

Een namen-treffer telt altijd, op elke regel. Een pad met `..`, met witruimte, of een pad dat alleen
op de root lijkt te beginnen, wordt gewoon gecontroleerd. De check is een vangnet tegen vergissingen,
geen grens tegen de agent: die kan de configuratie in de worktree van zijn run zelf aanpassen.

**Wat een run ziet.** De weigering noemt per treffer `veld:regel: soort`, nooit de waarde. Kan de
check niet draaien (lijst ontbreekt of onleesbaar), dan staat er `COULD NOT CHECK`, en dat weigert
ook. Een controller-run schrijft bij elke weigering een marker `sensitive-refs.json` (alleen soort
en aantal) in de run-map van de state-map. Eindigt zo'n run zonder Handoff en zonder PR, dan geeft
de tick hem terug met de vaste reden `reason_sensitive_refs` (label `needs_action`): zichtbaar, niet
stil open. Een geweigerde post van `forge issue comment` of `ask` laat geen post-failed-notitie
achter: die zou de geweigerde tekst bewaren. Wordt de Teruggegeven van de tick zelf geweigerd, dan
volgen in dezelfde tick een tweede poging zonder detail en een derde met alleen de vaste reden en de
sessie, zonder reden-argument en zonder transcriptlink (een naam telt ook op een vrijgestelde
regel); die derde sluit de run. Alleen als de check niet kan draaien (de lijst op de host is niet te
lezen), wordt ook de derde geweigerd: dan blijft de run open, wordt hij elke tick opnieuw geprobeerd
zonder verzoek naar de forge, en meldt de tick `COULD NOT CHECK` tot de lijst weer leesbaar is. Zie
[tick.md](tick.md).

**De lijst in een controller-run.** De tick leest de lijst op de host en zet een kopie in zijn
state-map (`sensitive-refs/<owner>__<repo>.txt`); een run in een werkplek leest die kopie, nooit het
secret. Kon de tick de lijst niet lezen, dan staat er een marker `unreadable` in plaats van de kopie.

**Beperking: nodes.** De kopie staat in de state-map van deze tick en bereikt een andere node niet.
Zolang het component aan staat, worden daarom starts en hervattingen (ook de beoordelaars) naar een
andere node uitgesteld met de vaste reden `sensitive-refs: list not available on node`. Een repo
die aan een node is vastgepind draait pas weer als het component uit gaat of het profiel verandert.
Een run die al op een node open stond toen het component aanging, leest de lijst van die node. Weigerde
de check daar een schrijfactie en eindigt de run zonder Handoff, dan komt hij terug als
`reason_no_handoff`, niet als `reason_sensitive_refs`: zijn marker staat op de node en de tick leest
hem niet. Met een leesbare eigen lijst werkt zo'n run gewoon.
Ontbreekt de lijst, dan stelt de tick alle starts van die repo uit met `sensitive-refs: list missing`.

## Bereik en bekende kost

Alleen getrackte bestanden (`git ls-files`) tellen. Gitleaks (`gitleaks dir`) scant echter de
hele repo-root, ook ongetrackte bomen zoals worktrees onder `.claude/worktrees`; lighthouse
filtert de treffers daarna tegen de getrackte set. Een root met veel ongetrackte bestanden maakt
de scan dus trager zonder dat die bestanden ooit in de uitvoer komen.

Een getrackt bestand dat in de werkmap ontbreekt, of een submodule, slaat alleen de inhoudscheck op
namen over; de check op een naam of patroon in het pad loopt gewoon (een treffer op regel `0`).

## De gelezen subset van de patroonconfig

Naast gitleaks leest lighthouse zelf de config, om regels op een pad en op vrije tekst (titel,
body, commentaar) toe te passen. Het leest alleen `id` en `regex` van een rule en de `regexes`
van een allowlist (`[allowlist]`, `[[allowlists]]`, `[[rules.allowlists]]`). Een treffer valt
weg als een allowlist-regex de gevonden waarde matcht; een rule zonder `regex` telt niet. Een
config met `stopwords`, `regexTarget`, `paths`, `condition` of `targetRules` in een allowlist, of met
`keywords`, `secretGroup`, `path` of `entropy` in een rule, is een fout (`COULD NOT CHECK`): lighthouse weigert dan
liever dan stil meer of minder te weigeren dan gitleaks bij een push. De tekstcontrole is de
Go-evaluatie van dezelfde regexen (RE2 in beide) en bewust geen tweede gitleaks-run per
schrijfactie.

Een allowlist-regex matcht de hele treffer, niet capture group 1: bij een rule-regex met een
capture group wijkt dit af van gitleaks (`regexTarget` `secret` is daar de standaard).

De tekstcontrole past elke regex per regel toe, niet over de hele veldtekst zoals gitleaks bij een
push over een bestand. Een rule-regex die over regelgrenzen heen matcht (bijvoorbeeld een sleutelblok
met `[\s\S]`) treft in een comment of body dus niet, ook al treft de pre-push-scan wel.

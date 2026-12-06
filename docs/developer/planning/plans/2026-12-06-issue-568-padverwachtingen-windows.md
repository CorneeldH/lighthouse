# Padverwachtingen en ongequote `C:\` in testfixtures — implementatieplan (#568)

> **Voor agents:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkboxen (`- [ ]`).

**Doel:** de test-helpers en verwachtingen geven op Windows (`C:\Users\…`) dezelfde padvorm als de code die ze toetsen, en quoten een pad dat in bash of JSON terechtkomt, zodat de ~150 rode Windows-tests uit #559 groen worden zonder dat Linux of macOS verandert.

**Architectuur:** één helper-wijziging (`fixturesetup.Fill` vult `{root}` met `filepath.ToSlash(root)`), daarna de verspreide verwachtingen die het pad zelf samenstellen (`root+"/x"` tegenover `filepath.Join`) en de plekken die een pad ongequote in JSON zetten. `ToSlash` is op Linux en macOS de identiteit, dus de wijziging is daar onzichtbaar; het bewijs voor Windows komt uit `windows-measure`.

**Tech stack:** Go (`path/filepath`, `encoding/json`), de pack-skill `lighthouse-go-standard`, `lighthouse-test-standard`.

**Spec:** geen; de acceptatiecriteria staan in issue #568 (`Refs #559`).

## Algemene randvoorwaarden

- Alleen testcode en fixtures veranderen. `internal/gitinvocations/walk.go:46-64` (bewuste `/`-uitvoer, vastgepind door `windows_test.go`) blijft ongemoeid: de verwachting volgt de code, nooit andersom.
- `{real:<pad>}` blijft native (`EvalSymlinks`); alleen `{root}` wordt `ToSlash`. Een fixture die beide mengt moet na de wijziging nog dezelfde string opleveren voor dezelfde map op Linux.
- Geen `t.Skip` en geen `runtime.GOOS`-tak om rood te ontwijken. Een verwachting die platformafhankelijk is, volgt de vorm van de code (`filepath.Join`) of `filepath.ToSlash`.
- De Python-spiegel `fill_fixture` (`tests/pack/python/_testkit.py:249`) leest dezelfde `cases.json`. Verandert de betekenis van `{root}` in Go, controleer dan of Python op Windows draait (`.github/workflows/windows-measure.yml`); zo niet, laat Python ongemoeid en noem dat in de PR.
- Buiten bereik: `ci/windows-measure.sh`, de hooks-job in `windows-measure.yml`, de macOS-timeout (#571), de vijandige `TMPDIR` (#648).
- Vóór elke commit: `lighthouse imports check` naast `[test_gate] command` (`lighthouse.toml`). Conventional Commits in het Nederlands, met de trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`. Nooit `--no-verify`.
- De PR krijgt een fragment in `changelog.d/` (Engels, zie `docs/releasing.md`).
- Geen wijziging onder `pack/` of in wat `init` schrijft, dus geen `init --upgrade`. Raakt een taak toch `pack/` of `tests/pack/fixtures`, controleer dan of `go run ./cmd/lighthouse init --upgrade` `No changes.` meldt.

**Meting.** Lokaal is Windows niet te meten. Per taak: Linux-tests groen (`go test ./<package>/...`), aan het eind de volledige `[test_gate] command`. Het Windows-bewijs is `windows-measure` (alleen niet-PR-events, `continue-on-error`: lees `go-test.txt` in de samenvatting) na een handmatige trigger op de branch of na de merge.

## Review focus

- `{root}` met een spatie of backslash in de naam (vijandige `TMPDIR`) op Linux: `ToSlash` mag de string niet veranderen.
- Een fixture die `{root}` en `{real:…}` in één string zet: beide delen blijven naar dezelfde map wijzen.
- Een test die `{root}` vergelijkt met `filepath.Join`/`os.Getwd`/`t.TempDir()` (native): breekt op Windows nadat `Fill` `/` geeft.
- Een pad met `"` of `\` in JSON: moet via `json.Marshal` en dus geldige JSON blijven.
- Een bash-commando in een fixture met `{root}`: na `ToSlash` geen backslash meer.

---

### Taak 1: `fixturesetup.Fill` vult `{root}` met `/`

**Bestanden:**
- Wijzig: `internal/fixturesetup/fixturesetup.go` (regel `value = strings.ReplaceAll(value, "{root}", root)`, ~r.61, plus de doc-comment)
- Test: `internal/fixturesetup/fixturesetup_test.go` (nieuw bestand als het niet bestaat)
- Wijzig: `internal/cli/worktreeaudit_test.go` (`nativeRootPaths`, r.175-179)

**Interfaces:**
- Verbruikt: niets.
- Levert: `Fill(t *testing.T, value, root string) string` ongewijzigd van signatuur; `{root}` wordt `filepath.ToSlash(root)`. Nieuw, voor taak 3: `JSONString(s string) string` in hetzelfde package, geeft `s` gequote als JSON-string-literal (met aanhalingstekens), via `json.Marshal`.

- [ ] **Stap 1: schrijf de falende test** `TestFillRootIsSlashForm` (met `{root}/x` en `root` uit `t.TempDir()`: verwacht `filepath.ToSlash(root)+"/x"`) en `TestJSONString` (invoer `C:\Users\x"y` geeft `"C:\\Users\\x\"y"`, en `json.Unmarshal` van het resultaat levert de invoer terug). Op Linux slaagt de eerste al; de tweede faalt op een niet-bestaande functie. Dat is bewust: de eerste test pint het gedrag voor Windows.
- [ ] **Stap 2: draai** `go test ./internal/fixturesetup/ -run 'TestFillRootIsSlashForm|TestJSONString' -v`; verwacht FAIL (`undefined: JSONString`).
- [ ] **Stap 3: implementeer** `JSONString` en pas `Fill` aan: `{root}` krijgt `filepath.ToSlash(root)`. Werk de doc-comment van `Fill` bij met de zin dat `{root}` in `/`-vorm staat, omdat de code die getoetst wordt `/` teruggeeft.
- [ ] **Stap 4: draai** `go test ./internal/fixturesetup/...`; verwacht PASS.
- [ ] **Stap 5: draai alle 9 aanroepers** `go test ./internal/gitinvocations/ ./internal/bashwrites/ ./internal/cli/ ./internal/commitgate/ ./internal/prbody/ ./internal/canary/ ./internal/repoidentity/`; verwacht PASS op Linux (identiteit). Loop de aanroepers daarnaast na op verwachtingen die op een native `{root}` rekenen: `internal/cli/worktreeaudit_test.go` (`nativeRootPaths` zoekt `regexp.QuoteMeta(root)` in de gefillde tekst en zet het deel erna naar native). Na de `ToSlash` in `Fill` staat daar `C:/…` en matcht die regex niet meer: laat `nativeRootPaths` op `filepath.ToSlash(root)` matchen en `root` + native rest teruggeven. Neem dit bestand op in de bestandenlijst van deze taak; `go test ./internal/cli/ -run TestWorktreeAuditCases` moet PASS blijven.
- [ ] **Stap 6: commit** `fix(fixturesetup): {root} in /-vorm en JSONString voor gequote paden (#568)`.

### Taak 2: verwachtingen in `gitinvocations`

**Bestanden:**
- Wijzig: `internal/gitinvocations/fixtures_test.go` (r.46-150: `Env`, `Command`, `Target`, `Here`), `internal/gitinvocations/inline_twins_test.go:21`
- Lees als analogie: `internal/gitinvocations/windows_test.go:24-52` (verwachting via `filepath.ToSlash(repo)`)

**Interfaces:**
- Verbruikt: `fixturesetup.Fill` uit taak 1 (levert `/`-pad).
- Levert: niets nieuws.

- [ ] **Stap 1: inventariseer** met `grep -n 'root' internal/gitinvocations/fixtures_test.go internal/gitinvocations/inline_twins_test.go`: markeer elke verwachting die `root` native plakt (`root+"/x"`, `filepath.Join(root, …)` in een verwachte waarde) terwijl `walk.go` `ToSlash` toepast (r.259, 277, 313). Noteer de lijst in de commit-body.
- [ ] **Stap 2: pas aan** per gemarkeerde plek: de verwachting gebruikt `filepath.ToSlash(...)` of de gefilde `{root}`; de gedekte invoer blijft native. De `Target` van `commit-plain` (`Target:C:/Users/…/001/x`) volgt zo uit `Fill`.
- [ ] **Stap 3: draai** `go test ./internal/gitinvocations/... -count=1`; verwacht PASS.
- [ ] **Stap 4: mutatiecontrole** (lighthouse-test-standard): zet in `walk.go` tijdelijk de `ToSlash` op r.259 weg en draai `TestFixtures`; verwacht nog steeds PASS op Linux (dan pint de test op Windows niets vast) → voeg in `windows_test.go` of een Linux-bruikbare test een geval toe dat de vorm vastpint met een backslash-pad via een injecteerbaar scheidingsteken, óf noteer dat de pin alleen op Windows bestaat. Zet de mutatie terug.
- [ ] **Stap 5: commit** `test(gitinvocations): verwachtingen in de /-vorm van walk.go (#568)`.

### Taak 3: pad in JSON quoten (`agentaudit`, `usageguard`)

**Bestanden:**
- Wijzig: `internal/agentaudit/plugins_test.go:18-19` (`userEntry`), `internal/usageguard/fixtures_test.go:154` (`{resume}` in de verwachte JSON)
- Lees eerst: `internal/agentaudit/command_test.go:8` (`TestScriptPath`, 32 gevallen) en de herkomst van `d.Resume` in `usageguard/fixtures_test.go` (~r.109)

**Interfaces:**
- Verbruikt: `fixturesetup.JSONString(s string) string` uit taak 1.
- Levert: `userEntry(installPath string) string` blijft dezelfde signatuur, maar bouwt `"installPath": ` + `fixturesetup.JSONString(installPath)` (let op: de aanhalingstekens zitten dan al in het resultaat).

- [ ] **Stap 1: test eerst** (Linux-bruikbaar): een test in `plugins_test.go` die `userEntry` aanroept met `/tmp/a"b\c` en `json.Unmarshal` op het resultaat eist zonder fout, met `installPath` terug gelijk aan de invoer. Draai en verwacht FAIL (`invalid character 'c' in string escape code` of een afwijkende waarde).
- [ ] **Stap 2: implementeer** `userEntry` met `JSONString`; draai de test, verwacht PASS.
- [ ] **Stap 3: usageguard**: bepaal wat `d.Resume` is (pad of tekst). De verwachte tekst is `{resume}/s1.handoff.md` (`tests/pack/fixtures/usage_guard/speech.json`), terwijl `HandoffPath` (`internal/usageguard/context.go:154`) `filepath.Join(d.Resume, name+".handoff.md")` geeft, met een backslash op Windows: los naast de JSON-escape ook dat scheidingsteken op. De vervanging gebeurt in de ruwe JSON-tekst vóór `json.Unmarshal` (`internal/usageguard/fixtures_test.go:154-156`), dus een kale native backslash is een ongeldige of verkeerde escape: vervang `{resume}/` als één geheel door de JSON-geëscapete inhoud (zonder aanhalingstekens, `strings.Trim(JSONString(…), "\"")`) van `d.Resume+string(filepath.Separator)`, zodat ook het scheidingsteken geëscapet wordt. Is het een pad, dan wordt `{resume}` in de verwachte JSON ingevuld met de inhoud van `JSONString` zonder omringende aanhalingstekens (`strings.Trim(…, "\"")`) of de placeholder in `cases.json` wordt een JSON-waarde zonder eigen aanhalingstekens; kies de kleinste wijziging en noem die in de commit-body. Pas `TestSpeechFixtures` aan en draai `go test ./internal/usageguard/... -count=1`.
- [ ] **Stap 4: `TestScriptPath`**: dit is geen quoting-probleem (geen commando in de tabel bevat het root-pad; ze gebruiken `$CLAUDE_PROJECT_DIR`, `~` of relatieve paden). `scriptPath` geeft via `filepath.Join`/`filepath.Clean` (`internal/agentaudit/command.go:291,321,323,327`) een native pad terug, terwijl `command_test.go:22-104` `plain + "/x/y.sh"` verwacht. Bouw de verwachtingen als `filepath.Join(plain, filepath.FromSlash(rel))` (zo ook voor `home` en `spaced`); draai `go test ./internal/agentaudit/...`.
- [ ] **Stap 5: commit** `test(agentaudit,usageguard): pad in JSON gequote (#568)`.

### Taak 4: de overige packages van #559

**Bestanden:** per package in deze volgorde, telkens alleen `*_test.go` en fixtures: `commitgate`, `hooks`, `kpi`, `ci/changelog`, `codelang` (`TestChainFrom`), `checkinstr`, `cli` (`TestExportTree`, push-workflows), `review` (`TestBuildPromptByteIdentical`), `triage`, `bashwrites`, `pins`, `pins/lane`.

**Interfaces:** verbruikt `fixturesetup.Fill` en `fixturesetup.JSONString`; levert niets nieuws.

- [ ] **Stap 1: zoek de twee patronen** per package: `grep -n 'root *+ *"/\|+ *"/' <pkg>/*_test.go` (verwachting plakt `/` terwijl de code `filepath.Join` doet, of andersom) en `grep -n '`"`+\|"\\"" *+' <pkg>/*_test.go` (pad ongequote in een string). Een treffer die niet in een pad terechtkomt dat bash of JSON leest, laat je staan.
- [ ] **Stap 2: beslis per treffer** met de regel van de AC: de verwachting volgt de vorm die de code teruggeeft (`filepath.Join` → native, `ToSlash` → `/`); een pad in JSON gaat door `JSONString`/`json.Marshal`, een pad in een gitconfig door `filepath.ToSlash`.
- [ ] **Stap 3: draai per package** `go test ./<pkg>/... -count=1`; verwacht PASS op Linux. Eén commit per package of per soort fout: `test(<pkg>): <wat> (#568)`.
- [ ] **Stap 4: onzekerheid**: voor een package waarvan je niet kunt bepalen welke vorm de code teruggeeft, lees de code; kun je het niet bepalen zonder Windows, laat de test staan en noem hem in de PR onder *Niet bewezen*.

### Taak 5: bewijs, fragment en afronding

**Bestanden:**
- Maak: `changelog.d/fix-padverwachtingen-windows.md` (front-matter `type:` zoals de naburige `fix-*`-fragmenten; Engelse tekst: tests expect `/`-form paths and quote paths on Windows)
- Wijzig: niets onder `pack/`.

- [ ] **Stap 1: volledige verificatie** `go test ./... -count=1` en `[test_gate] command` en `lighthouse imports check`; verwacht alles groen.
- [ ] **Stap 2: Windows-bewijs**: push de branch (`git push -u origin HEAD`) en vermeld in de PR dat `windows-measure` bij `workflow_dispatch` op deze branch de voorbeelden uit de issue moet tonen (`gitinvocations.TestFixtures/commit-plain`, `…/commit-after-cd-and`, `usageguard.TestSpeechFixtures/base_prompt`, `agentaudit` `userEntry`). Dit draait alleen op een niet-PR-event; zonder die run staat in de PR *Niet bewezen: Windows*, geen groen vinkje.
- [ ] **Stap 3: commit** `docs(changelog): fragment voor padverwachtingen op Windows (#568)`, daarna `/lighthouse-write-pr 568`.

## Zelfcontrole

- AC 1 → taak 1; AC 2 → taken 1 en 3 (+4); AC 3 → taken 2 en 4; AC 4 → taak 5 (Windows alleen via CI, eerlijk benoemd).
- `JSONString` wordt in taak 1 gedefinieerd en in taken 3 en 4 gebruikt, met dezelfde signatuur.
- Risico: `ToSlash` raakt alle 40 `Fill`-aanroepen; op Linux is dat de identiteit, op Windows bewijst alleen CI het.

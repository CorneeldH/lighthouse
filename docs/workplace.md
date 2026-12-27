# Werkplek

De werkplek is de kant van de dispatcher die een run een plek geeft: een workspace klaarzetten, daar
een agent in starten, de sessies lezen, alles stoppen en de workspace opruimen. Er zijn twee adapters,
gekozen met `[dispatch] workplace` in `host.toml` (zie [tick.md](tick.md)): `kenn-forge` (standaard)
praat met kenn-forge, `local` werkt met een git worktree en een losgekoppelde `claude -p` op deze host.
De code staat in `internal/workplace` (interface, regels, levenscyclus), `internal/workplace/kennforge`
(de HTTP-adapter) en `internal/workplace/local` (de lokale adapter). Het ontwerp staat in
[architecture/dispatcher.md](architecture/dispatcher.md); de tick zelf staat in [tick.md](tick.md).

## De interface

`workplace.Workplace` heeft acht methoden: `Prepare(branch)` geeft een klare workspace,
`Spawn(ws, launch)` start de agent en geeft zijn sessie, `Sessions(workspaceID)` leest de
agentsessies, `Stop(workspaceID, sessionIDs)` beëindigt de processen, `Kill(workspaceID, sessionIDs)`
beëindigt alleen de claude van die sessies, `Remove(workspaceID, options)` verwijdert de workspace
(met `Force` ook als hij vuil of niet gepusht is, zie *Geforceerd opruimen*),
`Lookup(workspaceID)` leest het pad (`worktree_path`) en de branch (`git_head_ref`) van een workspace, en
`Discard(workspaceID)` vergeet een start waarvan de agent nooit verscheen (de adapter wist dan de
drager). Een workspace die forge niet meer kent (een 404 op de sessielijst of op `Lookup`) is
`workplace.ErrGone`; een workspace zonder `worktree_path` is voor `Lookup` een fout. Elke
subprocess-aanroep (git, systemctl, podman) loopt via een injecteerbare
`workplace.Runner`. Een onbekende exitcode of time-out is een fout, nooit een negatief signaal:
onmeetbaar is niet "weg" en niet "schoon".

## kenn-forge

De rest van dit deel geldt alleen voor de kenn-forge-adapter.

### Prepare

`Prepare` leest alle workspaces van forge. Forge toont die van elke repo, dus een bestaande workspace
telt alleen als `repo.provider` gelijk is aan `[forge] kind` en `repo.repo_path` gelijk aan
`[forge] repo`, zonder hoofdlettergevoeligheid (forge geeft `repo_path` in kleine letters). Daarbinnen
telt de workspace waarvan `git_head_ref` de issue-branch is. Is er geen, dan maakt `Prepare` er een met
`POST /api/v1/repo/<kind>/<repo>/workspaces` en wacht tot de status `ready` is (standaard 60 s).

Daarna volgt de workspace `origin/<branch>`, als die branch bestaat. Dat doet
`workplace.FollowRemote`, dat de lokale adapter ook gebruikt (zie [Lokaal](#lokaal)):

- Een nieuwe workspace komt bij forge op `origin/HEAD`, niet op de branch: `Prepare` doet
  `checkout -B <branch> --track origin/<branch>`.
- Een gevonden workspace kan werk van een eerdere run bevatten, dus nooit `checkout -B` over eigen werk.
  Staat de workspace op de issue-branch, dan volgt een fast-forward (`merge --ff-only`), en alleen
  als `HEAD` een voorouder is van `origin/<branch>`. Loopt de workspace alleen vóór
  (`origin/<branch>` is een voorouder van `HEAD`), dan start de run op `HEAD` zoals die staat, vuil
  of niet, net als bij `HEAD` gelijk aan `origin/<branch>`. Dat zijn commits van een eerdere run die
  nog niet gepusht zijn, bijvoorbeeld na een usage-pauze of een handoff zonder push; er gaat niets
  verloren (#356). Is `HEAD` geen voorouder en ook geen nazaat, bijvoorbeeld na een rebase en
  force-push van de branch, dan geldt de regel voor eigen werk hieronder.
- Staat de workspace op een andere branch (bijvoorbeeld `main`), dan geldt ook de regel voor eigen
  werk. Een fast-forward zou daar die andere branch verplaatsen; lokale `main` gaat dus nooit mee.

De regel voor eigen werk: een eigen commit staat op geen enkele `origin`-ref
(`rev-list HEAD --not --remotes=origin`) en heeft geen patch-gelijke commit op `origin/<branch>`
(`git cherry`). Na een rebase krijgen de commits van een eerdere run een nieuwe SHA op origin; die
zijn dus geen eigen werk. Een merge-commit telt wel als eigen werk, want `git cherry` toont die niet.
Een vuile werkboom (`status --porcelain`, ongevolgde bestanden inbegrepen, net als
`workplace.Dirty`) telt ook als eigen werk. Een ongevolgd bestand dat de branch wel volgt, zou
`checkout -B` bovendien weigeren.

- Geen eigen werk: `Prepare` schakelt om met `checkout -B <branch> --track origin/<branch>`.
- Wel eigen werk: `HEAD` blijft staan en `Prepare` geeft een `*workplace.OwnWorkError`. Die noemt de
  workspace, het aantal eigen commits en of de werkboom vuil is (#269). De dispatcher claimt de run
  en sluit hem als `returned`. Dan plaatst hij een `🤖 Teruggegeven` met de reden
  `reason_own_work`, de workspace en het aantal commits. Zo start de run nooit stil op een
  verouderde `HEAD`, en geen latere tick start dezelfde trigger opnieuw. Lukt de post niet, dan
  sluit de run als `start_failed` en probeert `retry` het nog één keer.
- Een `resume` gaat nooit terug om eigen werk. Hij zet dezelfde sessie voort, en die maakte het werk
  in deze workspace. De dispatcher en `workplace.Launch` starten hem in de workspace die de
  `OwnWorkError` noemt, op `HEAD` zoals die staat (#356).

### Het dragercontract (paia#1661)

`Spawn` schrijft vóór de handoff een drager: een JSON-bestand dat het forge-target leest om de agent te
starten. Het contract:

- **Pad:** `<statemap>/carriers/<workspace-id>.json`. De statemap is een absoluut pad. Het workspace-id
  moet een veilige bestandsnaam zijn (`[A-Za-z0-9][A-Za-z0-9._-]*`); anders weigert `Spawn`.
- **Rechten:** mode `0600`, de map `0700`, ook als de map al bestond met ruimere rechten. Het bestand
  wordt atomair geschreven (tempbestand en rename).
- **Velden:** `version` (`1`, of `2` als er een `unset` in staat), `repo`, `issue`, `session_id` (een UUID v4 in kleine letters), `mode`
  (`start` of `resume`), `profile`, `args`, `env`, `unset` (alleen als er iets in staat), `created_at`
  (RFC 3339, UTC).
- **`args`**, in deze volgorde:
  1. `--permission-mode auto`, of `--permission-mode bypassPermissions` als het profiel van de run
     `permission_mode = "bypassPermissions"` zet (zie [tick.md](tick.md)). Alleen een issue-run zonder
     weigerlijst krijgt die mode; een onderzoeksrun en een geplande run blijven `auto`. De drager
     weigert een andere waarde en `bypassPermissions` samen met een weigerlijst.
  2. `--strict-mcp-config` (staat in elke run)
  3. `--allowedTools=Read(~/.claude/plugins/cache/**)` (staat in elke run). Een skill leest zijn eigen
     referentiebestanden uit de plugin-cache, buiten de worktree. In `auto` kan de classifier die `Read`
     met een permissieprompt stilzetten, en die beantwoordt niemand (#246). Eén argument met `=`, want
     de vlag neemt meer waarden en zou anders het volgende argument opslokken.
  4. `--mcp-config <pad>`, alleen als het profiel een MCP-config heeft (absoluut pad)
  5. `--append-system-prompt-file <pad>` (absoluut pad)
  6. `--session-id <uuid>` bij `start`, `--resume <uuid>` bij `resume`
  7. `--model sonnet`, alleen op de native lane
  8. de prompt als laatste argument. Hij mag niet met `-` beginnen (claude zou hem als vlag lezen) en
     geen NUL-byte bevatten; anders weigert `Spawn`.
- **De dialoog "Teach auto mode about your environment?" staat niet in `args`, maar in
  `.claude/settings.json` (#1196).** Claude Code opent die dialoog in een sessie met
  `--permission-mode auto` zolang `skillOverrides["auto-mode-setup"]` niet `"off"` is en
  `autoMode.environment` leeg is. Een controller-run kan hem niet beantwoorden: de sessie
  verwerkt geen meldingen zolang hij openstaat, een subagent-rapport blijft in de wachtrij en de tick
  ziet een stille sessie tot `max_wait`. Een tweede `--settings` in `args` kan de sleutel niet
  meegeven: Claude Code 2.1.332 gebruikt van meerdere `--settings` alleen de laatste (proef: een
  SessionStart-hook in de eerste schreef met één `--settings` een marker en met twee niet), zodat de
  hooks uit de `--settings` van het doel verloren gaan. De `args` blijven dus ongewijzigd, en `init`
  zet de sleutel in `.claude/settings.json`; de run start in de worktree en leest hem daar.
  - **Gevolg:** de dialoog blijft ook weg voor een gebruiker van de repo. Wie hem voor zichzelf
    terug wil, zet in `.claude/settings.local.json` (gitignored)
    `{"skillOverrides": {"auto-mode-setup": "on"}}`. Dat wint van de projectwaarde, en de andere
    sleutels van `skillOverrides` blijven (proef met Claude Code 2.1.332).
  - **Bestaande waarde wint:** `init` zet de sleutel alleen als hij ontbreekt; een waarde die het
    project al heeft, ook `"on"`, en andere sleutels onder `skillOverrides` blijven staan. De sleutel
    staat in `settings_keys` van `created.toml`, zodat `uninstall` hem weer weghaalt.
- **`env`:** `LIGHTHOUSE_CONTROLLER_RUN` (de session-id van de run) en `LIGHTHOUSE_STATE_DIR`, en voor een
  hostprofiel ook `CLAUDE_CODE_TMPDIR` (#1255), niet voor een run op een node. Met de eerste twee schrijft de hook
  `permission-check` een permissie-prompt van de sessie naar `<statemap>/runs/<sessie>/permission.json`;
  de tick leest dat bestand (zie *Afloop* in [tick.md](tick.md)). `CLAUDE_CODE_TMPDIR` is `scratch.Dir`
  (`~/.cache/lighthouse/scratch`, zie [tick.md](tick.md#scratchpads-van-claude-code)), zodat de
  scratchpads van de run op schijf staan en niet op tmpfs; `NewCarrier` krijgt het pad als `scratchDir`
  (`workplace.ScratchDir()`), en `WriteCarrier` maakt de map aan (`EnsureScratchDir`, mode 0700, alleen op
  `self`; `nodeserve` geeft een leeg pad; de lokale adapter doet dat ook bij zijn spawn). Het profiel `software` krijgt de variabele niet: dat bij een gedeelde devcontainer een
  hostpad op dezelfde plek is gemount, is niet bewezen. In de container is `/tmp` bovendien al schijf
  (gemeten in de spike van #1255), dus de winst zit op de host. Zonder pad (`scratchDir` leeg, geen
  absolute `HOME`) valt de variabele weg; een map die niet te maken is laat wel `WriteCarrier` en de spawn falen.
- **`unset`:** namen van omgevingsvariabelen (`[A-Za-z_][A-Za-z0-9_]*`, gesorteerd) die het target
  uit de omgeving van de agent haalt voordat hij start. Een geplande run zet hier elke variabele die
  een forge-token kan bevatten (`GH_TOKEN`, `GITHUB_TOKEN`, `GITLAB_TOKEN` en `token_env`): de agent mag
  het token niet erven. De lokale werkplek doet dit zelf met `env -u <naam>`. Een issue-run zet niets,
  en het veld ontbreekt dan.
- **Onbekende versie: weigeren.** Een target dat een `version` niet kent, start niets. Zo faalt een
  target dat `unset` niet kent dicht: een drager met `unset` heeft versie `2`, en een target dat alleen
  versie `1` kent, weigert hem in plaats van de agent met het token in zijn omgeving te starten.
  Lighthouse kan bij kenn-forge niet vragen welke versies een target kent (er is geen endpoint voor);
  een target dat de versie niet controleert, start een geplande agent met zijn eigen omgeving. Dat
  restrisico ligt bij het target.
- **Geen isolatie van credentials op de lokale werkplek.** `env -u` haalt alleen de variabelen weg. De
  agent draait als dezelfde gebruiker als de tick: wat die gebruiker kan lezen (de `hosts.yml` van
  `gh`, git-credentials, `/proc` van andere processen) kan de agent ook lezen.
- **`bypassPermissions` is een opt-in met een risico (#1098).** De mode slaat de classifier en de gewone
  permissieprompts over. Deny-regels (die uit de settings; of `--disallowedTools` onder bypass weigert is niet bewezen, dus de drager combineert bypass nooit met een weigerlijst: `NewCarrier` weigert dat, zie `internal/workplace/carrier.go` en het commentaar bij de onderzoeksrun in `internal/dispatch/apply.go`), expliciete ask-regels, weigeringen door hooks en het verwijderen
  van kritieke paden gelden nog steeds, en sommige daarvan vragen nog om toestemming; de detectie via
  `permission-check` blijft dus nodig. `--tools` blijft de grens, en verder kan de run alles wat de
  tick-gebruiker kan. Onder `workplace = "local"` is een profiel geen container: de lokale werkplek
  leest het profiel niet en start `claude -p` direct op de host, dus daar zegt `bypassPermissions` niets
  over isolatie. De Dependabot-herstelrun (`/lighthouse-fix-pr` op een `dependabot/*`-branch) loopt ook in `bypassPermissions` op een bypass-profiel; die run verwerkt code van derden, waar de classifier de laatste bescherming tegen prompt-injectie was, dus gebruik er een apart profiel voor als dat ertoe doet. Claude Code weigert de mode als root. Lighthouse controleert dat niet zelf: de agent
  start niet en laat geen sessie achter, en regel 15 (*start onzeker: geen sessie gevonden*, zie
  [tick.md](tick.md)) geeft de run pas na `max_wait` terug, en `retry` herhaalt dat. Wie dat
  diagnosticeert, kijkt dus eerst of de agent als root draait.
- **Nooit een token.** De drager heeft er geen veld voor en `env` bevat er geen. Het forge-token blijft
  in `[dispatch.forge] token_file` en wordt per verzoek gelezen.
- **Het target verbruikt de drager** en voert precies `args` uit, niets toevoegen of weglaten.
  Verbruikt het target hem niet, dan blijft hij staan tot lighthouse hem wist. Lighthouse wist hem
  precies in deze gevallen:
  1. een niet-aangenomen spawn (`ErrNotAccepted`, zie hieronder);
  2. decide geeft een run terug met "start onzeker: geen sessie gevonden" (`Discard`, zie *Afloop* in
     [tick.md](tick.md)), zodat een laat startend target niets meer start;
  3. `Remove` na een geslaagde `DELETE` of een 404;
  4. `Cleanup` ziet dat forge de workspace niet meer kent (`ErrGone`).

  Na een onzekere spawn (`ErrUncertain`) blijft de drager staan: er kan een agent draaien.

### Spawn: drie uitkomsten

`Spawn` stuurt `POST /api/v1/workspaces/{id}/runtime/agent-handoffs` met `{"target_key", "message"}` en
verstuurt nooit een tweede POST. Er zijn drie uitkomsten:

1. **Aangenomen.** Het antwoord heeft een `session.key`. `Spawn` geeft de sessie terug.
2. **Niet aangenomen** (`workplace.ErrNotAccepted`). Er draait geen agent en de drager is gewist. Dat
   geldt voor: geen target voor het profiel, een ongeldige drager, een mislukte schrijfactie, een
   mislukte sessielezing vóór de POST, een token-bestand dat ontbreekt of leeg is, een verbinding die
   niet tot stand komt (de dial faalt, er is niets verstuurd), een 4xx of 3xx (een redirect wordt nooit
   gevolgd), en een 5xx waarna de herlezing slaagt en geen nieuwe sessie van deze run toont.
3. **Onzeker** (`workplace.ErrUncertain`). Er kan een agent draaien. De drager blijft staan. Nooit een
   tweede spawn. Dat geldt voor: een time-out (30 s), een verbinding die breekt nadat het verzoek
   verstuurd is, een antwoord dat niet te lezen is of geen JSON is, een 2xx zonder `session.key`, en een
   5xx waarna de herlezing mislukt.

**De herlezing.** Na een 5xx en na elke onzekere uitkomst leest `Spawn` de sessies één keer opnieuw. Een
sessie telt alleen als ze nieuw is (een key die vóór de POST niet bestond) en van deze run: met het
`session_id` van de run (die wint), of nog zonder `session_id`. Een nieuwe key met een ander `session_id`
is bewezen niet van ons, want de drager geeft `--session-id` mee. Vindt de herlezing zo'n sessie, dan is
de spawn aangenomen. Zo niet:

- na een 5xx met een geslaagde herlezing: niet aangenomen, en de adapter wist de drager, zodat een laat
  startend target hem niet meer verbruikt;
- na een 5xx met een mislukte herlezing: onzeker. Of er een agent startte, is niet te meten, en
  onmeetbaar is nooit "niet aangenomen";
- na een onzekere uitkomst: onzeker.

**Het 5xx-besluit.** Spec §6 zegt dat een 5xx "niet aangenomen" is. Maar de agent kan gestart zijn vóór
de 5xx; daarom de herlezing.

**Een laat startende agent.** Verschijnt de agent van een eerdere poging pas na de herlezing, dan is zijn
rij al `start_failed` (of door decide teruggegeven als "start onzeker"), zonder
`workplace_session`. Zijn key staat dus op geen enkele rij. Zo'n sessie telt als **vreemd**: bezet
zolang ze `working` is of binnen `max_wait` actief, en `ForeignLive` houdt de workspace staan. Het
opruimen stopt haar nooit.

### Launch en AdoptSessions

`Launch` loopt na `runs.Take`: `Prepare`, `runs.SetWorkplace`, `Spawn`, `runs.SetSession`. De uitkomst:

- `Accepted`: de rij heeft de sessiekey.
- `NotAccepted`: de rij is gesloten als `start_failed`, met de fout van `Prepare` of `Spawn` als reden.
  Mislukt `SetWorkplace`, dan sluit `Launch` de rij ook als `start_failed` (er is niets gestart, en een
  rij zonder `workspace_id` zou nooit sluiten). `Launch` geeft die reden terug; apply zet hem op de
  logregel van de tick en in de 🤖 Teruggegeven onder de Gestart (zie [tick.md](tick.md)).
- `Uncertain`: `Launch` geeft **tegelijk een fout** terug, alleen als diagnose (de oorzaak van de twijfel).
  De rij blijft open zonder sessie. De aanroeper (#114) mag voor dit paar nooit opnieuw spawnen.

`Launch` toetst `Busy` niet zelf. De aanroeper (decide, #114) toetst `Busy` vóór elke start, ook vóór
een tweede poging.

`AdoptSessions(ctx, db, w, repo)` loopt aan het begin van de precheck van de tick. Het legt alleen de
sessiekey vast van een open run met een workspace maar zonder key (een onzekere start), als zijn
`session_id` in de sessies staat. Een sessie die al eigen is van een rij van het issue (`own.Has`) telt
niet: een resume-run deelt het `session_id` van de eerdere run, en diens sessie kan nog in de lijst
staan. Het sluit, stopt en vergeet nooit iets, en een run die het niet kan opzoeken houdt zijn lege key;
de fouten worden samengevoegd en de andere runs worden wel opgezocht. Wat er met een sessie moet die
niet verschijnt (start onzeker) of die te lang loopt (`max_runtime`), beslist decide; zie *Afloop* in
[tick.md](tick.md).

### Een run op een andere node

Een profiel met `node` in `host.toml` (zie *Nodes* in [tick.md](tick.md#nodes)) draait op een andere
forge-node dan die van `[dispatch.forge]`. De adapter spreekt dan de hub aan via de fleet-routes: elk
forge-pad `/api/v1/<pad>` wordt `/api/v1/fleet/hosts/<node_id>/<pad>` (het node-id met `url.PathEscape`).
Voor `self` blijft elk pad zoals het was. Gemeten aan forge v0.7.0.

Dat is het kanaal voor de levenscyclus (workspace, target, status). De inhoud van een run loopt langs
een tweede kanaal, rechtstreeks naar `lighthouse serve` op de node (hieronder).

**Twee kanalen.**

- *Hub*: workspace en target aanmaken, de stand van een sessie, opruimen.
- *`lighthouse serve` op de node*: de routes onder `/api/node/v1/` (pakket `internal/nodeapi`; de server
  is `internal/nodeserve`, de client `kennforge/nodeclient.go`). Elke aanroep draagt een bearer-token:
  de tick leest het uit `serve_token_file` van de node (`[dispatch.nodes.<naam>]`), de node uit
  `[node] token_file` van zijn eigen `host.toml`. `serve_url` is https, of http naar loopback. De tick
  leest per tick eerst `GET /api/node/v1/info`; staat daar een andere `version` dan `1`, of antwoordt
  de node niet, dan is elke aanroep naar die node voor die tick niet meetbaar (eenmaal gevraagd per
  tick). Zonder `[node]` mount `serve` de routes niet (404).

De routes: `PUT workspaces/{id}/launch` (instructies en drager schrijven) en `DELETE .../carrier`,
`GET runs/{session}/permission`, `GET workspaces/{id}/transcript/{session}`, `POST .../follow`,
`POST .../relocate`, `GET .../git`, `GET .../sessions`, `POST .../stop` en `.../kill`, `PUT usage`,
`GET markers` en `DELETE markers/{session}`. De git-routes zoeken de worktree op bij de eigen forge van
de node; de statemap-routes raken alleen de state dir van de node.

Wat op een node anders werkt:

- **Bereikbaarheid.** `GET /api/v1/snapshot?include_peers=true` van de hub (niet `/fleet/snapshot`, die
  bestaat niet) lijst de leden. Een node is bereikbaar als zijn `nodeID` in `hosts` staat en `reachable`
  waar is; een node die er niet staat, is onbereikbaar.
- **404.** De hub antwoordt zelf 404 `fleet host not found` voor een node die hij niet kent of niet
  bereikt. Die eigen 404 is altijd onzeker (`workplace.ErrUncertain`): de tunnel kan terug zijn voor de
  snapshot gelezen is, en "weg" zou de run sluiten en een tweede start toelaten. Een andere 404 telt
  alleen als `workplace.ErrGone` als de node bereikbaar is; anders onzeker.
- **Sessies.** `/runtime` van de hub kent geen `session_id`; de sessies van een workspace komen daarom
  van `GET .../sessions` op de node. Een eigen agent wordt herkend aan de forge-key die `Spawn`
  vastlegt (`Own`). `AdoptSessions` werkt op een node via dat kanaal.
- **Stop en Kill.** Beide gaan naar `POST .../stop` en `.../kill` op de node, die met het profiel
  (dezelfde unit en devcontainer-regels als hierboven) de claude stopt. De node moet daarvoor
  `[dispatch.profiles.<naam>]` kennen met de profielnamen die de tick gebruikt: ontbreekt het profiel
  in de `host.toml` van de node, dan antwoordt de node 400 op transcript, stop en kill.
- **MCP-config.** `mcp_config` van een profiel met `node` is een pad op die node; de tick stuurt het
  ongewijzigd mee en leest het niet.
- **Stand.** De stand komt uit het gespiegelde transcript, zoals op `self`.
- **Transcript.** Gespiegeld naar de tickhost (zie *Transcripten*); `FollowRemote` loopt via `POST
  .../follow`.
- **Opruimen.** `Cleanup` en de sweep gaan via de node (`.../git`, `DELETE .../carrier`); de git-metingen
  gebeuren op de node.
- **Drager.** Het pad is `<statemap>/carriers/<node>/<workspace-id>.json` (node = het `node_id`), zodat
  twee nodes met hetzelfde workspace-id elkaars drager en achterblijver niet raken. Voor `self` is het
  pad `<statemap>/carriers/<workspace-id>.json`. De drager van een run op een node schrijft de node zelf
  (`launch`).
- **Markers en usage.** De resume-markers staan op de node en worden per tick gelezen
  (`GET markers`); de rem is per node. Een node waarvan de markers niet leesbaar zijn, is voor die tick
  dicht met reden `markers not readable`. De tick stuurt PAUSE en het alarm elke tick naar de node
  (`PUT usage`); de bestanden daar zijn `0600` in een `0700`-map, en de uid van de container moet
  overeenkomen.
- **Vervallen.** `liveOwn` en de runtime-gebaseerde `remoteStop` bestaan niet meer: een run op een node
  kent dezelfde bezetmelding en dezelfde afloop als op `self`.

Eisen aan de node: `host.toml` met `[node] token_file`, `[dispatch.forge]` (met token) en
`[dispatch.profiles]`, en `lighthouse ask` op het `PATH`; zie [install.md](install.md#a-node-for-another-host).

### Transcripten

`workplace.Transcripts` is een optionele interface naast `Workplace`:
`Transcript(ctx, workspaceID, sessionID)` leest het transcript van één sessie, zoals
`workplace.ReadTranscript` hieronder. De map is `~/.claude/projects/<cwd, elk teken buiten
[A-Za-z0-9] als '-'>` (`workplace.ProjectDir`). Een 404 van forge blijft `workplace.ErrGone`.

- Profiel `software`: claude draait in de gedeelde devcontainer en houdt zijn transcripten in een
  volume dat de host niet kan lezen (eigenaar een subuid, mode 700). De adapter haalt daarom de
  bestanden van de sessie uit de container: per devcontainer (dezelfde `podman ps` als bij `Stop`)
  één `podman exec <c> sh -c <script>`, dat `<sessie>.jsonl` en `<sessie>/subagents` als tar
  uitvoert, of exit 3 geeft als de sessie daar niet staat. De adapter pakt alleen die bestanden uit
  in een tijdelijke map, leest ze en ruimt de map op. Staat de sessie in geen container, dan
  wikkelt de fout `fs.ErrNotExist`; een falende `podman` is een fout van de tick (#237).
  Met de hand: zoek de container met `podman ps --filter label=devcontainer.local_folder` en lees
  `podman exec <container> sh -c 'cat "$HOME/.claude/projects/<map>/<sessie>.jsonl"'`, waarbij
  `<map>` de projectmap uit `workplace.ProjectDir` is.
- Elk ander profiel: de map op deze host. Staat die er niet, dan is dat `workplace.ErrNotMeasurable`:
  de run is niet meetbaar, en dat is geen fout van de tick.
- Een run op een node: de tick haalt de bestanden op via `GET .../transcript/{session}` (een tar met
  per bestand de bytes vanaf een offset) en spiegelt ze in de state dir van de tickhost onder
  `mirror/<node>/<sessie>/`; daar leest `ReadTranscript` ze. Het profiel in de aanvraag moet de node
  kennen. Voor `software` draait de node daarvoor `mktemp`, `wc`, `tail` en `head` in de devcontainer
  (ook de self-container heeft die nu nodig, voor het transcript). Levert `serve` het transcript niet
  (onbereikbaar, 5xx, 401/403, een antwoord dat niet op de spiegel past), dan is dat
  `workplace.ErrUnanswered`: de hele run is die tick niet meetbaar en nooit stil. Alleen geen transcript
  (404 `no_transcript`) of een transcript zonder tijdstempel is een run zonder transcript, zoals op `self`.

Het transcript van een opgeruimde `software`-run staat nog in het volume `claude-state`, op de host
onder `~/.local/share/containers/storage/volumes/claude-state/_data/<ProjectDir>/<sessie>.jsonl`; het
volume gooit niets weg. De eigenaar is een subuid, dus met de hand: `podman unshare cat <pad>`. De
gewone weg is agentsview, via de regel `transcript:` in de 🤖 Teruggegeven (`[dispatch] transcript_url`,
zie [tick.md](tick.md#dispatch-in-hosttoml)); agentsview vindt de runs met de prefix
`/home/corneel/.kenn/forge/worktrees` in `sync_include_cwd_prefixes` (personal_ai_agent). Entire heeft
geen record van een run zonder commit, zoals een nacontrole (#624).

`workplace.ReadTranscript(dir, sessionID)` leest `<sessie>.jsonl` en de subagent-transcripten onder
`<sessie>/subagents` en geeft een `Transcript`: de laatste gebeurtenis over alle draden (`LastEvent`),
per draad de laatste (`Threads`; `""` is de hoofdthread), het commando waarop de sessie niet startte
(`UnknownCommand`) en of er een assistent-beurt was (`AssistantTurn`). `LastText` en `LastTextAt` zijn
de tekst en de tijd van de laatste assistent-regel van het hoofdtranscript met tekst (meer tekstblokken
in één regel met een regeleinde verbonden); `tool_use`, `thinking`, een lege tekst, zijspoor-regels
(`isSidechain`) en de subagenten tellen niet (#624). Een kapotte of afgebroken laatste regel telt niet mee. Ontbreekt het hoofdtranscript, dan wikkelt de fout `fs.ErrNotExist`; heeft geen
draad een regel met tijd, dan is het `ErrNotMeasurable`.

`LastTool` en `LastToolAt` zijn de nieuwste `tool_use` van het hoofdtranscript als `<tool> — <kern>` en
de tijd van zijn regel (#623): de kern is `command` bij Bash, `file_path` bij Read, Edit en Write,
`pattern` bij Grep en Glob, `skill` bij Skill en `description` bij Agent, volledig en zoals geschreven;
een andere tool, of een blok zonder kernveld, is de kale naam. Zijspoor-regels en subagenten tellen niet.

`workplace.GitStand` (#623) is het aantal gewijzigde, nieuwe, verwijderde en ongevolgde bestanden van
een werkplek plus de korte sha en het onderwerp van zijn laatste commit (`<korte sha> <onderwerp>`); `Measured` is onwaar als git niet te vragen was,
en de nullen betekenen dan niets. Op `self` leest `workplace.ReadGitStand` de werkplek; voor een run op
een node is de optionele interface `GitMeter` (`Stand(ctx, workspaceID)`, `GET workspaces/{id}/git`) de
weg. Tick toont het in het detail van een Teruggegeven, zie [tick.md](tick.md#afloop).

`Background` telt het achtergrondwerk van het hoofdtranscript dat nog loopt (#270). Een start is het
`toolUseResult` van een Bash-call met `backgroundTaskId`, of van een Agent-call met `status:
async_launched` en een `agentId`, of van een `SendMessage` die een subagent hervat (`resumedAgentId`):
die loopt weer, ook na een eerdere `<task-notification>` (#299). Een einde is een `<task-id>` in een
regel die geen assistent-regel is (de `<task-notification>`), of het resultaat van een `TaskStop`
(`task_id` met `message`). Een taak telt als hij na zijn laatste start geen einde had. Starts in
een subagent-transcript tellen niet: de async subagent zelf is al een taak van het hoofdtranscript.
Een taak die tot het einde van de sessie doorloopt zonder melding (een server op de achtergrond) blijft
tellen; dan beslissen de stilte- en looptijdregels van de tick.

`TurnOpen` is waar als er na de laatste `stop_hook_summary` van het hoofdtranscript nog een user- of
assistent-regel staat: claude nam na haar Stop een nieuwe beurt, op de melding van achtergrondwerk,
en de forge-stand van die Stop is verouderd. Een sessie die midden in een beurt stopte, telt ook als
open. Zonder `stop_hook_summary` (geen Stop-hooks) blijft het onwaar.

### Stop

`Stop(workspaceID, sessionIDs)` leest het `worktree_path` van de workspace en bepaalt de unit:
`<unit_prefix><profiel>-<basename van het pad>` (`unit_prefix` uit `[dispatch.forge]` in `host.toml`, verplicht, geen standaard), waarbij elke byte buiten `[A-Za-z0-9_-]` een streepje
wordt (een multibyte teken geeft er dus meer). Dan:

1. `systemctl --user stop <unit>`; de exitcode telt niet (een unit die er niet is, faalt).
2. `systemctl --user is-active <unit>` beslist: alleen `inactive` of `failed` is gestopt. Alles anders is
   een fout.
3. Alleen bij het profiel `software` draait claude in de gedeelde devcontainer, buiten de cgroup van de
   unit, en forge heeft geen stop-endpoint. Dan zoekt `Stop` in elke devcontainer, via
   `podman ps --filter label=devcontainer.local_folder` (alleen de sleutel). De gedeelde container hoort
   bij de checkout van de launcher, en dat kan een andere repo zijn dan die van de run (#237); een
   filter op de hoofdcheckout van de repo vond dan niets en stopte stil niets. Het sessie-id is een
   verse UUID, dus een vreemd proces past er niet op. Daarna doet `Stop` per container en per
   sessie-id `pgrep -f <id>` (rc 0 draait, rc 1 weg, de rest een fout), `pkill -f <id>` en tot vijf keer
   een `pgrep` om te bevestigen.

`Stop` weigert een leeg sessie-id vóór elke aanroep: `pgrep -f ""` en `pkill -f ""` raken elk proces in
de gedeelde devcontainer, ook vreemde sessies.

### Kill

Een claude blijft na zijn laatste antwoord draaien, ook als forge zijn sessie `done` noemt. Een hervatting
van dezelfde sessie (`--resume <sessie>`) weigert forge zolang die oude claude leeft: een 500
`submit initial message failed` (#206). Ook een nieuwe start in dezelfde worktree faalt zo: de unit van
de oude run draait door zolang zijn claude leeft, en de launcher start de nieuwe met dezelfde
unitnaam. `systemd-run` weigert die (`Unit … was already loaded`), de pane sterft, en forge geeft
dezelfde 500 (#237). `Kill(workspaceID, sessionIDs)` beëindigt daarom alleen de
claude-processen van de gegeven sessies, op sessie-id, en raakt de unit nooit: een vreemde sessie in
dezelfde worktree draait door.

- Profiel `software`: per container (dezelfde `podman ps` als bij `Stop`) en per sessie-id `pgrep -f <id>`,
  `pkill -f <id>` en tot vijf keer een `pgrep` om te bevestigen.
- Elk ander profiel: dezelfde stappen op deze host, zonder `podman exec`.

Draait er niets met dat id, dan is dat geen fout. Een onmeetbare `pgrep` of een proces dat `pkill`
overleeft wel. Ook `Kill` weigert een leeg sessie-id vóór elke aanroep.

De tick roept `Kill` op twee plekken aan (zie *Afloop* in [tick.md](tick.md)): bij het sluiten van een run
als `done`, `handoff` of `question`, en vlak vóór de handoff van een start of hervatting, na de
claim, op de claudes van de gesloten eigen runs in de workspace (`workplace.Earlier`).

### Eigen en vreemd

`runs.SessionKeys` geeft per rij van het issue (open en gesloten) met een `workplace_session` die key en
het `session_id` van de rij. `workplace.Own.Has` beslist daarmee of een sessie **eigen** is. Daarvoor
moeten twee dingen gelden:

1. haar key staat op een rij van het issue;
2. haar `session_id` bij forge is leeg, of gelijk aan het `session_id` van die rij.

Elke andere sessie is **vreemd**. `Busy`, `ForeignLive`, de stopselectie van `Cleanup` en de zoektocht van
`AdoptSessions` gebruiken alle vier deze ene regel.

Waarom de key: een resume-run krijgt een nieuwe rij met hetzelfde `session_id` als de eerdere run.
Mislukt de start van zo'n resume zonder key, dan zou een late agent met dat `session_id` op het
`session_id` alleen als eigen gesloten sessie tellen: `Busy` zag dan geen bezetting (een tweede spawn) en
`Cleanup` stopte haar. Op de key telt ze als vreemd.

Waarom ook het `session_id`: de herlezing na een spawn neemt een nieuwe key zonder `session_id` aan en
legt die vast. Was dat in werkelijkheid een vreemde agent die tussen de voorlezing en de herlezing
startte, dan vult forge later haar eigen `session_id` in. Dat wijkt af van dat van de rij, dus telt ze
vanaf dan als vreemd. Op de key alleen bleef ze voor altijd eigen, en `Cleanup` zou de hele unit met de
vreemde agent erin stoppen.

### Bezet (#31)

`workplace.Busy(sessions, own, open, activity, now, maxWait)` geeft de eerste sessie die de werkplek
bezet maakt. `own` komt uit `runs.SessionKeys`; `open` bevat de `session_id`'s van de open runs.

- Een sessie van een **open** run (op `session_id`, als eerste getoetst) is bezet zolang ze niet `done`
  is.
- Een sessie die eigen is (`own.Has`, zie hierboven), is een **gesloten eigen** sessie en telt niet: dat
  is geen reden om te wachten.
- Elke andere sessie is **vreemd** (ook een laat startende, zie hierboven): bezet als ze `working` is, of
  `waiting` en haar laatste activiteit onbekend of jonger dan `max_wait` is. De activiteit komt uit het
  transcript van de sessie en valt terug op `updated_at` van forge. `done` is nooit bezet.

`BusyReason` geeft de tekst voor de gebruiker; een lege state heet daar `unknown`. De reden bestaat omdat
een tweede agent in dezelfde worktree het werk van de eerste stuk kan maken.

`ForeignLive(sessions, own)` geeft de eerste sessie die niet eigen is en niet `done`, ook een stille.

### Opruimen (#85)

`Cleanup(candidate)` verwijdert een workspace alleen als er niets mee verloren gaat. Een kandidaat zonder
workspace-id is een fout van de aanroeper: `Cleanup` geeft een fout en legt niets vast. Het doet niets bij
een kandidaat die nog in de controller staat, of waarvan het issue of de workspace een open run heeft: een
lopende run wordt nooit afgebroken. Daarna, in deze volgorde, en elke stap die de workspace moet laten staan is een
**achterblijver** (`Leftover`, in `tick_state` met soort `cleanup`, per repo en workspace):

1. Het pad. Heeft de kandidaat geen pad, dan zoekt `Cleanup` het op met `Lookup`. Een 404 daar telt als
   verwijderd, net als in stap 2; een andere fout wordt `not measurable: lookup: …`. Geen absoluut pad:
   `not measurable: no workspace path`, zonder `Stop` en zonder `Remove`. `git -C ""` of een relatief
   pad zou de werkmap van het proces meten.
2. Sessies lezen. Kent forge de workspace niet meer (`ErrGone`, een 404), dan telt hij als verwijderd,
   net als na een 404 op `Remove`: de drager wordt gewist en het achterblijver-record verdwijnt. Lukt het
   wissen van de drager niet, dan blijft hij staan als `not measurable: discard: …`. Andere fout:
   `not measurable: sessions: …`.
3. Eigen keys lezen (`runs.SessionKeys`). Mislukt: `not measurable: session keys: …`.
4. Een niet-`done` vreemde sessie (`ForeignLive`, ook een stille): `foreign session <key>`. Een
   vreemde sessie stopt lighthouse nooit; de workspace blijft onder haar staan.
5. De eigen sessies (`own.Has`) stoppen (`Stop`, met hun `session_id`'s). Vlak ervoor leest `Cleanup` de
   open runs opnieuw: een run die `lighthouse run` sinds de eerste check claimde, telt zijn agent hier als
   eigen, en `Stop` zou hem beëindigen; dan blijft alles staan. `Stop` beëindigt de hele systemd-unit van
   de worktree, dus dat gebeurt pas nadat stap 4 geen vreemde sessie vond. Het gebeurt vóór de git-checks:
   een eigen agent die nog werkt, kan na de check niets meer committen. Een eigen sessie zonder
   `session_id` die niet `done` is, is niet te stoppen: `not measurable: own session <key> has no
   session id`. Mislukt `Stop`: `not measurable: stop: …`.
6. Een vuile worktree: `uncommitted changes`, met als recept `git -C <pad> status`, gevolgd door de
   keuze om te committen en te pushen of de wijzigingen weg te gooien. Onder git-status vallen ook
   untracked bestanden. Eén uitzondering, alleen op self: is de enige vuilheid een onafgemaakte merge
   (`MERGE_HEAD`, geen untracked bestanden, geen gewijzigd pad buiten `HEAD...MERGE_HEAD`, dus de
   wijzigingen die de merge binnenbrengt), staat `MERGE_HEAD` op een `origin`-ref en zit `HEAD` in de
   gemergede PR, dan doet `Cleanup` zelf `git merge --abort` en gaat door met stap 7. Vlak voor de abort
   leest `Cleanup` de open runs opnieuw, zoals in stap 9: een run die intussen geclaimd werd, werkt
   misschien in die merge, en dan blijft alles staan. Is de worktree na een geslaagde abort nog vuil,
   dan blijft hij `uncommitted changes`. Zit `HEAD` niet in de gemergede PR, of is er geen gemergede PR
   (`MergedHead` leeg): `unfinished merge`, met recept `git -C <pad> merge --abort`. Een handmatige
   wijziging of conflictoplossing op een pad dat de merge binnenbrengt, telt als merge-vuilheid: bij een
   gemergede PR gaat die met de abort verloren. Twee bewakers gaan aan de abort vooraf. Is het pad niet
   de toplevel van zijn eigen worktree (na `filepath.EvalSymlinks`; een map zonder `.git`-link ligt in
   een omsluitende repo, en `git -C` zou die merge afbreken), dan is dat `not measurable: <pad> is not a
   worktree toplevel`. Een octopus-merge (meer dan één regel in het `MERGE_HEAD`-bestand van de
   worktree) wordt nooit afgebroken: `uncommitted changes`. Op een node blijft elke vuile worktree
   `uncommitted changes`, omdat `GitMeter` geen merge-staat draagt.
7. Commits op geen enkele `origin`-ref: `unpushed commits`. Is `HEAD` gelijk aan de head-SHA van de
   gemergede PR (`MergedHead`), dan telt dat niet: elke PR wordt squash-merged en GitHub verwijdert de
   branch, dus zonder deze uitzondering bleef elke afgeronde workspace staan.
8. Een fout bij git: `not measurable: <fout>`. Een worktree die niet meetbaar is, is nooit "schoon".
9. Opnieuw de open runs. `lighthouse run` neemt geen `tick.lock`: een run die tijdens de git-checks
   geclaimd werd, op het issue of op de workspace, houdt de workspace. Onleesbaar:
   `not measurable: open runs: …`. Eén venster blijft open: een `lighthouse run` die de workspace met
   `Prepare` al vond maar zijn run nog niet claimde, ziet `Cleanup` niet. Die start mislukt dan als
   `start_failed`, en de volgende tick doet de tweede poging in een nieuwe workspace. Er gaat geen werk
   verloren: de workspace was schoon en gepusht.
10. `Remove`. Een 409 van forge is `forge refused: dirty worktree (409)`. Een andere fout wordt
   `not measurable: remove: <fout>`, en `Cleanup` geeft die fout ook terug. Een 404 telt als al weg.
   Na een geslaagde `DELETE` of een 404 wist de adapter de drager; lukt dat niet, dan is dat een fout van
   `Remove`.

Een vuile of niet-gepushte workspace heeft dus zijn eigen sessies gestopt en blijft staan;
`lighthouse cleanup` en `/api/cleanup` tonen bij een vuile leftover het recept naast de reden
(`recovery`). Is de workspace verwijderd, dan verdwijnt ook zijn achterblijver-record.

## Lokaal

`workplace = "local"` laat de tick draaien zonder kenn-forge: geen `[dispatch.forge]`, geen `target_key`.
Een run is een git worktree onder `<repo>/.claude/worktrees/` (altijd daar: de adapter leest `[worktree] root` niet, zie
[de worktree-root](getting-started.md#where-the-worktrees-live)) en een `claude -p` die de adapter
losgekoppeld start (`setsid -f` van util-linux) en laat doorlopen als de tick klaar is. De adapter werkt
alleen op Linux: hij leest `/proc/<pid>/environ` en `/proc/<pid>/stat`. Op een andere host geven de
methoden van `Procs` de fout `local workplace: needs /proc, which only linux has`. De eisen aan de host
staan in [host-assumptions.md](host-assumptions.md); `claude`, `git` en `setsid` moeten op het `PATH`
van de tick staan.

### De acht methoden

- `Prepare(branch)`: de worktree die git al voor de branch heeft, of een nieuwe onder
  `<repo>/.claude/worktrees/<id>`, ook als `[worktree] root` een andere plek zet. Een bestaande worktree die de adapter niet zelf maakte, wordt
  *adopted*: hij blijft van de gebruiker en `Remove` verwijdert hem nooit van schijf. Een lege branchnaam
  of een naam die met `-` begint, weigert `Prepare`; een branch die in de hoofdcheckout staat ook. Daarna
  volgt `workplace.FollowRemote` de `origin/<branch>`, met dezelfde regels als bij kenn-forge (zie
  [Prepare](#prepare)). Nieuw is een worktree alleen als de branch hier nog niet bestond; een gevonden
  worktree of een bestaande lokale branch met eigen werk dat origin mist, houdt zijn `HEAD`, en
  `Prepare` geeft de `*workplace.OwnWorkError` ongewijzigd door, zodat de dispatcher de run teruggeeft
  (#269). Om de checkout van de gebruiker schoon te houden zet `Prepare` `/.claude/worktrees/` in
  `<git-common-dir>/info/exclude`, als het er nog niet staat.
- `Spawn(ws, launch)`: bouwt de drager (`workplace.NewCarrier`, dezelfde `args` als bij kenn-forge) zonder
  er een bestand van te schrijven, en start `claude -p` met die `args` en de `env` van de drager. Een
  fout vóór de start is `ErrNotAccepted` en start niets, ook een onschrijfbare statemap of een `claude`
  buiten het `PATH`. De start gaat één keer; het kind schrijft
  zelf zijn pid-bestand. Verschijnt dat binnen 10 s niet, dan is de uitkomst `ErrUncertain`.
- `Sessions(workspaceID)`: per launch met een pid-bestand `working` zolang de pid bestaat met dezelfde
  starttijd, anders `done`. Een gebruiker die `claude --resume` draait of het transcript volgt, houdt de
  run dus niet in leven. Zolang `claude -p` leeft, is de stand `working`, ook als hij op
  achtergrondwerk wacht; de regel van #270 (`Background` en `TurnOpen`, zie
  [Transcripten](#transcripten)) leest het transcript en geldt hier ongewijzigd.
- `Stop` en `Kill(workspaceID, sessionIDs)`: doen hetzelfde, want een lokale run heeft geen zachtere
  stop. Ze beëindigen elk gemerkt proces van de sessie-id's: SIGTERM, tot 5 s wachten, dan SIGKILL. Een
  leeg sessie-id weigeren ze vóór elk signaal. Elk signaal gaat via een pidfd (`os.FindProcess`), en pas
  nadat het merk en de uid van die pid opnieuw gelezen zijn; zo raakt een signaal nooit een proces dat de
  pid intussen hergebruikt. Zonder pidfd (een oude kernel) blijft alleen die herlezing vlak voor het
  signaal.
- `Remove(workspaceID)`: beëindigt elk gemerkt proces van de sessies van de workspace. Bij een eigen
  worktree gebeurt dat na de `Dirty`-check en vóór `git worktree remove`; een vuile worktree is `ErrDirty`
  en er wordt niets beëindigd. Een worktree waarin een run zelf een worktree aanlegde, is ook `ErrDirty`:
  `info/exclude` verbergt `.claude/worktrees/` voor `Dirty`, en `git worktree remove` zou de geneste
  worktree met zijn werk wissen. Bij een adopted of verdwenen worktree beëindigt `Remove` alleen de
  processen en wist de records, zonder `Dirty`-check en zonder `git worktree remove`. `Cleanup` slaat een
  sessie over die `done` is, terwijl een klare claude een dev-server kan achterlaten; het merk vindt die
  nog. De lokale branch blijft staan. Met `Force` slaat `Remove` de `Dirty`-check over en draait het
  `git worktree remove --force`; een geneste worktree blijft `ErrDirty`, en een adopted worktree gaat
  ook dan nooit van schijf.
- `Lookup(workspaceID)`: het pad uit het record en de branch uit `git worktree list`, zodat een branch die
  met de hand is gewisseld zichtbaar is. Alleen bij een verdwenen worktree met nog gemerkte processen
  komt de branch uit het record.
- `Discard(workspaceID)`: vergeet de launches zonder pid-bestand, na het beëindigen van de processen
  die hun merk dragen.
- `Transcript(workspaceID, sessionID)`: leest `~/.claude/projects/<map>` op deze host, zoals
  `workplace.ReadTranscript`.

Een worktree die git niet meer kent (na `git worktree prune`) is `ErrGone`, behalve zolang er nog een
gemerkt proces van een sessie van de workspace draait: dan blijft de workspace bestaan, zodat decide de
run kan stoppen.

### Bestanden

Onder `StateDir/local/<owner>/<name>/` (de statemap is `${XDG_STATE_HOME:-~/.local/state}/lighthouse/dispatch`):

- `workspaces/<id>.json`: `{id, path, branch, adopted, created_at}`.
- `sessions/<id>/<key>.json`: per launch `{key, session_id, mode, started_at}`.
- `sessions/<id>/<key>.pid`: de pid en de starttijd van claude (veld 22 van `/proc/<pid>/stat`).
- `logs/<key>.log`: stdout en stderr van `claude -p`.

Elk bestand wordt atomair geschreven (tempbestand en rename), met mode `0600`; de mappen zijn `0700`.
Het workspace-ID is `local-<slug>-<6 hex>`, de sessiesleutel `<session_id>.<8 hex>`.

### Het merk en zijn grens

Claude Code start elk Bash-commando in een eigen sessie, dus een sessie of procesgroep van claude
bereikt niet wat claude startte. Wel erft elk kind de omgeving. `Spawn` zet daarin
`LIGHTHOUSE_CONTROLLER_RUN=<session_id>`: het merk van de run. De processen van een run zijn alle
processen van deze gebruiker met dat merk in hun omgeving: claude, zijn Bash-commando's, testruns,
dev-servers en MCP-servers, ook als claude zelf al weg is. De tick slaat zijn eigen pid over.

De grens: een proces dat zijn omgeving wist (`env -i`) of naar een andere gebruiker of container gaat,
ontsnapt aan het merk en wordt nooit beëindigd. Een interactieve sessie van de gebruiker draagt het
merk niet en valt er buiten. Andersom houdt een tmux-server (of iets vergelijkbaars) die een run start
het merk, en ook elke latere sessie op die server, dus `Kill` bereikt die ook; onder `-p` is dat
onwaarschijnlijk.

### De omgeving van de run

De run erft de omgeving en de umask van de tick, met `HOME`, `PATH` en `GH_TOKEN`, plus het merk en
`LIGHTHOUSE_STATE_DIR` (daarmee schrijft de hook `permission-check` zijn bestand). De run heeft dus de
rechten van de dispatcher: wie `GH_TOKEN` heeft, heeft ze ook in `claude`. Geef die token alleen de rechten
die een run mag hebben. De run erft de omgeving van wie hem start: een `lighthouse run` die je met de hand
vanuit een Claude Code-sessie start, geeft de variabelen `CLAUDECODE` en `CLAUDE_CODE_*` van die sessie
door aan de run, dus start hem vanuit een gewone shell. Een tick onder systemd of cron heeft ze niet.

`CLAUDE_CODE_TMPDIR` (#1255) komt niet uit de omgeving van de tick maar uit de `env` van de drager, en alleen
voor een hostprofiel op de host (niet voor een run op een node); het profiel `software` heeft hem niet, want in de devcontainer staat `/tmp` al op
schijf en een hostpad op dezelfde plek in de container is niet bewezen. Zie het dragercontract hierboven.

### Overstap tussen adapters

Elke methode met een workspace-ID zonder voorvoegsel `local-` geeft een gewone fout:
`workspace <id> is not a local workspace`. Dat is geen `ErrGone`, anders zou `Cleanup` de workspace van
kenn-forge als verwijderd markeren. Omgekeerd weigert `kennforge.Adapter` een ID dat met `local-`
begint. Wie `workplace` omzet op een host met open runs of workspaces, sluit die runs en ruimt die
workspaces met de hand op.

### De gedeelde contract-suite

`internal/workplace/workplacetest` is het contract dat elke `workplace.Workplace`-adapter houdt. Elke
adapter draait dezelfde gevallen (`workplacetest.Run`) tegen een eigen `Fixture`: de lokale adapter in
`internal/workplace/local/contract_test.go`, kenn-forge in `internal/workplace/kennforge/contract_test.go`.
Een gedrag dat de ene adapter heeft en de andere niet, valt daar op.

## Wie roept dit aan

Apply (`internal/dispatch`) roept `Busy` en `Launch` aan, voor `lighthouse tick` en `lighthouse run`
(zie [tick.md](tick.md)). Apply toetst `Busy` vóór `runs.Take`, dus vóór elke start en ook vóór een
tweede poging, en start de agent met `Launch` als laatste stap. De instructies van de run schrijft
apply naar `<statemap>/runs/<sessie>/instructions.md` (bestand 0600, map 0700); de statemap is
`${XDG_STATE_HOME:-~/.local/state}/lighthouse/dispatch`. `AdoptSessions` loopt in de precheck van de
tick, en de `activity` (laatste transcript-gebeurtenis per sessiekey) komt uit de transcriptmeting.
`Sweep` roept `Cleanup` aan, elke tick na apply, voor elke repo waarvan de precheck slaagde: ook als de
repo niet *due* is, want een vuile workspace die de gebruiker later opruimt verandert de vingerafdruk
niet. Een repo zonder leesbaar board slaat de tick over, dus van geen enkel issue is dan bekend dat het
de controller verliet en wordt niets verwijderd. De kandidaten komen uit de runrijen
(`runs.Workspaces`): één per workspace, met het issue en de branch van de laatste rij. Per kandidaat:

- Staat het issue op `Controller`, of heeft het een open run, of staat het op `To do` met een eigen
  🤖 Geparkeerd als laatste protocol-comment (een geparkeerd issue), dan blijft de workspace staan en
  verdwijnt een oud achterblijver-record. Een geparkeerd issue telt als in de controller: de tick zet het
  zelf terug. Een legacy `On hold`-issue telt nog hetzelfde.
- Anders zoekt `Sweep` de head-SHA van de laatst gemergede PR van de branch op (`MergedHead`; een PR uit
  een fork telt niet). Mislukt dat, dan is de workspace een achterblijver met
  `not measurable: merged PR: …`.
- Dan `Cleanup`, met een kandidaat zonder pad: `Cleanup` zoekt het op.

Een verwijderde workspace (ook een 404) krijgt `workspace_removed_at` op al zijn runrijen en wordt
daarna niet meer getoetst. De fout van één kandidaat houdt de andere niet tegen.

### Geforceerd opruimen (#121)

De workspace van een geplande run (zie [tick.md](tick.md#geplande-runs)) volgt andere regels. Wat
telt, is gecommit en gepusht, of mislukt met een reden in de database; het transcript blijft bestaan.
Er staat dus niets in wat bewaard moet worden, en de belofte "er gaat niets verloren" geldt alleen voor
issue-workspaces.

- Een open run houdt alleen de workspace vast waarop hij zelf staat (zelfde node en workspace-id).
  Een open run van schema A houdt de workspace van schema B niet vast, en ook niet die van een eerdere
  poging van A: elke poging heeft een eigen branch en workspace. `Controller` en `MergedHead` spelen
  geen rol.
- Zonder open run erop gaat `Cleanup` door tot en met het stoppen van de eigen sessies. Eigen zijn de
  sessies van de runs van hetzelfde schema (`runs.ScheduleSessionKeys`; ook `AdoptSessions` zoekt
  daarop). Een levende vreemde sessie houdt de workspace ook hier vast.
- Daarna slaat `Cleanup` de checks op vuil en niet gepusht over en roept `Remove` aan met `Force`.
  De lokale adapter verwijdert de worktree met `git worktree remove --force`. kenn-forge weigert een
  vuile workspace met 409 en kent geen force-parameter; de adapter zet de worktree daarom eerst met
  lokale git terug: `git reset --hard` en `git clean -ffdx`, met `core.fsmonitor=false` en
  `core.hooksPath=/dev/null`, want de config van de worktree kan van de agent komen. Op een andere
  node is er geen lokale git, en dan weigert een geforceerde `Remove` vóór er iets verandert.
- Weigert de adapter toch (een geneste worktree, of nog een 409), dan blijft de workspace een
  achterblijver met `forced remove refused: <fout>`.
- Vóór `reset` en `clean` controleert de adapter dat `worktree_path` een gekoppelde worktree is (niet
  de hoofdcheckout) en dat de echte HEAD de `scheduled/…`-tak is die de forge noemt. Een agent die
  `git checkout -b x` doet, laat een worktree achter die de geforceerde sweep voortaan altijd
  weigert (`not "scheduled/…" as the forge says`): zo'n workspace ruim je met de hand op.
- Een workspace die geen runrij noemt, ziet de sweep niet. Dat gebeurt als een tick sterft tussen
  `Prepare` en `SetWorkplace` van een geplande start; zo'n workspace ruim je met de hand op.

### Workspace zonder worktree-map en een niet-bare clone (#478)

Een workspace waarvan de worktree-map op deze host ontbreekt, kon `Cleanup` niet meten: `git status`
op een map die er niet is geeft exit 128, en de workspace bleef als `not measurable` achter. Een
map die weg is, bevat niets ongecommits meer. `Cleanup` ruimt zo'n workspace daarom op, alleen op
`self` en alleen als er ook geen werk in de branch verloren gaat:

- de PR van de branch is gemerged (`MergedHead` is gevuld), of
- de branch staat nergens meer: niet in de clone en niet op origin (`OrphanChecker.BranchNowhere`).
  De adapter vraagt dat aan een andere worktree onder dezelfde worktree-root
  (`WorktreeRoot`), want die deelt de refs en `origin` van de clone. Is er geen andere worktree,
  of faalt git, dan blijft de workspace een achterblijver met `not measurable: branch of the missing
  worktree: …`. Staat de branch nog ergens, dan is de reden `worktree directory is gone, but branch
  <b> still exists`.

`Remove` krijgt dan `RemoveOptions.Orphan`: de adapter slaat `discardWork` over en stuurt
`DELETE /api/v1/workspaces/<id>?force=true`. Dirty en unpushed worden niet gemeten.

De tick meldt ook een kenn-forge-clone die geen bare repo meer is (`kennforge.CheckClone`): zodra
`core.bare` niet `true` is of `core.worktree` gezet is, weigert kenn-forge elke `DELETE` van een
workspace met een 500. De tick leest dat per repo, via een andere worktree onder de worktree-root,
en print `lighthouse: cleanup <repo>: kenn-forge clone <pad> is not bare (…)` met het herstel
(`git -C <clone> config --unset core.worktree && git -C <clone> config core.bare true`). De tick
eindigt dan met exit 1. Zonder worktree onder de root is er niets om de clone uit af te leiden, en
dan zwijgt de check. De oorzaak was een `git init` met een geërfde `GIT_DIR` en `GIT_WORK_TREE`;
de bron van `GIT_WORK_TREE` is niet gevonden.

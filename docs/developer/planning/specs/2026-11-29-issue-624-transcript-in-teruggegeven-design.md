# Transcript van een teruggegeven controller-run vindbaar (#624)

Issue: [#624](https://github.com/CorneeldH/lighthouse/issues/624). Milestone 18, *Controller:
betrouwbaar onbemand draaien*.

## Waarom

Een controller-run die eindigt zonder Handoff of Vraag krijgt een algemene reden, zoals "geen
handoff of vraag" of "nacontrole: criteria open". De echte oorzaak staat in het transcript. Dat
transcript staat in het podman-volume `claude-state`, en lezen kan daar alleen met
`podman unshare`. Voorbeeld: run 1058 (`/lighthouse-close-issue 583`) kreeg "nacontrole: criteria
open", maar stopte omdat de lighthouse-binary in de container ouder was dan de repo.

Het doel: wie een 🤖 Teruggegeven ziet, leest in één oogopslag waarom de run stopte, en vindt met
één klik het hele transcript.

## Besluiten over de ontwerpvragen

1. **agentsview-prefix: genoeg.** Met de prefix `/home/corneel/.kenn/forge/worktrees` in
   `sync_include_cwd_prefixes` vindt agentsview de controller-runs uit het volume (getest: 0 → 3259
   sessies, sessie `2d2ce405…` gevonden). De config staat in personal_ai_agent
   (`deploy/beelink/agentsview/config.toml`), dus de wijziging is een eigen issue daar, met een link
   op #624. Let bij het live zetten op dit punt: de eerste sync stuurt alle 3259 sessies naar de
   embeddings. Agentsview en Entire worden geen onderdeel van lighthouse. Lighthouse draait ook in
   repo's en op hosts zonder agentsview.
2. **Lighthouse spiegelt niet zelf.** Het volume gooit niets weg, ook niet van opgeruimde runs, en
   agentsview leest het met de prefix. Een eigen kopie per run, zoals `mirror/<node>/<sessie>/` voor
   runs op een andere node, voegt niets toe. Het zou ook een nieuwe controllerfunctie zijn (no-go
   van deze milestone).
3. **Entire: niets.** Entire maakt alleen een checkpoint bij een commit. Runs zonder commit vallen
   buiten zijn ontwerp, en dat zijn er weinig. Juist de nacontroles horen daarbij, maar agentsview
   vangt die op. Dit komt alleen in de docs.
4. **De Teruggegeven toont de laatste assistent-tekst en een link.** De laatste tekst beslaat één à
   twee regels, afgekapt. De link gaat naar het transcript in agentsview.

## Doelen

- Een 🤖 Teruggegeven die de tick plaatst nadat hij het transcript las, toont de laatste tekst
  van Claude in die sessie, afgekapt.
- Diezelfde Teruggegeven toont een link naar het transcript, als de host een sjabloon voor die
  link heeft.
- `docs/workplace.md`, *Transcripten*, beschrijft waar het transcript van een opgeruimde run staat
  en hoe je het leest.

## Niet-doelen

- De rest van `detail` (laatste toolaanroep, `git status`, permissie, roborev-bevindingen). Dat is
  #623, dat op dit veld voortbouwt.
- Een eigen spiegel of opslag van transcripten in lighthouse.
- Wijzigingen in agentsview, Entire, kenn-forge of personal_ai_agent vanuit deze repo.

## Anti-doelen

- De reden verandert niet. `reason:` blijft kort en herkenbaar, voor mens en parser.
- Zonder sjabloon in `host.toml` ziet de comment er precies zo uit als nu, op de nieuwe
  `detail` na. Geen kapotte of lege link.
- Een transcript dat de tick niet kan lezen, laat de teruggave niet falen.

## Aanpakken

- **A. Het bestaande veld `detail` en een eigen regel voor de link. Gekozen.** `RenderReturned`
  heeft al een parameter `detail`, die alle aanroepen nu leeg laten. De laatste tekst gaat daarin.
  De link komt als eigen regel in de kop. Dit past op wat er al is, en #623 vult hetzelfde veld
  verder. De host-specifieke URL blijft uit de repo.
- **B. De tekst achter de reden** (`reason: geen handoff of vraag: "…"`), via het bestaande
  `ReasonArg`. Niet gekozen: de reden wordt een lange regel, tests en lezers van de reden moeten
  mee, en #623 moet de tekst later weer losmaken.
- **C. Alleen een link, geen tekst.** Niet gekozen: je moet dan altijd doorklikken.

## Ontwerp

### De comment

````text
🤖 Teruggegeven
reason: nacontrole: criteria open
session: 2d2ce405-b19e-4a00-adf3-f00654bc83cd
transcript: http://100.76.126.126:8080/sessions/2d2ce405-b19e-4a00-adf3-f00654bc83cd

```
lighthouse forge leest lighthouse.toml niet in. … De binary is dus ouder dan de repo.
```
````

- `transcript:` staat direct na `session:`, alleen als de tick het transcript las en de host een
  sjabloon heeft. De regel staat buiten het codeblok, zodat GitHub de URL klikbaar maakt.
- Het codeblok is het bestaande `detail`-blok van `RenderReturned` (via `clean`).

### De laatste assistent-tekst

- `workplace.Transcript` krijgt twee velden: `LastText string` (json `last_text,omitempty`), de
  tekst van de laatste assistent-regel van het **hoofdtranscript** met een `text`-blok, en
  `LastTextAt time.Time` (json `last_text_at,omitempty`), de tijdstempel van die regel. Een regel
  met alleen `tool_use` of `thinking` telt niet. Subagenten tellen niet.
- `scanWork` vult de velden: die functie leest het hoofdtranscript al helemaal. Een lange
  `tool_result` aan het eind verdringt de tekst dus niet. Een kapotte laatste regel telt niet mee,
  zoals nu. *(eigen keus na spec-review, r1-f4)*
- Een hervatte run gebruikt de sessie en het transcript van een eerdere run opnieuw
  (`runCtx.silent`, `internal/dispatch/decide.go`). `detail` komt daarom alleen als
  `LastTextAt` op of na `row.StartedAt` ligt. Anders zou de tekst van de vorige run er staan
  alsof die de oorzaak is. *(eigen keus na spec-review, r1-f1)*
- Afkappen bij het vullen van `detail`: witruimte samengevoegd tot enkele spaties, ten hoogste 300
  tekens (runes), met `…` erachter als er meer was. Daarna gebroken op een woordgrens bij
  ongeveer 100 tekens per regel, want GitHub breekt een codeblok niet af. Zo zijn het hooguit drie
  korte regels. *(eigen keus na spec-review, r1-f5)*
- De kennforge-adapter (`podman exec`) en de node-spiegel lezen via `ReadTranscript`. Het veld
  komt dus overal mee waar de tick een transcript heeft.

### Waar het veld gevuld wordt

- `runCtx.returned` (`internal/dispatch/decide.go`) zet een nieuw Action-veld `Detail` vanuit
  `c.state.Transcript.LastText`, afgekapt, als er een transcript is. Dat geldt voor elke
  teruggave via `runCtx.returned`, niet alleen `reason_no_handoff` en `reason_closecheck_open`:
  het kost niets extra, en ook bij andere redenen helpt de laatste tekst.
- Teruggaven die buiten `runCtx.returned` ontstaan, krijgen geen `detail` en geen link. Het gaat om
  de KindClose die `settleUnstartedFixPR` omzet, en de teruggaven bij `decide.go:585` en `:1554`.
  #623 kan ze later meenemen. *(eigen keus na spec-review, r1-f3)*
- `apply.go` geeft `a.Detail` door aan `RenderReturned` op de plek van `KindReturn` (nu regel
  176). De andere aanroepen (startfout, eigen werk en dergelijke) hebben geen transcript en
  houden `""`.

### De link

- Nieuwe sleutel in `host.toml`: `[dispatch] transcript_url`, een sjabloon met `{session}`,
  bijvoorbeeld `"http://100.76.126.126:8080/sessions/{session}"`. Het is een sleutel van de host,
  niet van de repo: de URL hangt af van waar agentsview draait. Agentsview gebruikt de kale
  Claude-sessie-UUID in zijn URL (vastgesteld op 2026-11-29: `web_url` van de agentsview-MCP is
  `http://100.76.126.126:8080/sessions/<session_id>`).
- Validatie bij het laden: leeg is uit. Anders moet het met `http://` of `https://` beginnen en
  `{session}` bevatten; zo niet, dan is dat een configfout met een duidelijke melding, zoals bij de
  andere `[dispatch]`-sleutels.
- `RenderReturned` krijgt de link als extra argument (of een kleine optie-struct; dat kiest de
  bouwer). De sessie-id is `workplace.SafeSession`, dus invullen zonder escapen is veilig.
- De link komt alleen bij een teruggave waarvan `Decide` het transcript las
  (`c.state.Transcript != nil`). `runCtx.returned` geeft dat door in de Action, als vlag of als
  kant-en-klare link. Een sessie die nooit draaide (`reason_start_failed`) heeft geen transcript,
  en agentsview dus geen pagina: een link zou dood zijn. `reason_park_marker_gone` en de
  teruggaven die alleen in `apply.go` ontstaan (`returnOwnWork`, `returnStartFailed`) komen niet
  uit een run met een gelezen transcript (`issueCtx`, of `apply.go` zonder `c.state`), en krijgen
  daarom ook geen link. *Keuze van Claude bij de builder-check; reden verbeterd na spec-review,
  r1-f7.*
- De link komt alleen bij een run op deze host (`row.Node == ""`). Agentsview op de tickhost
  indexeert alleen zijn eigen volume. Het transcript van een run op een andere node staat daar
  niet, ook al leest de tick het via `mirror/<node>/<sessie>/`. De laatste tekst komt wel mee: die
  komt uit de spiegel. *(eigen keus na spec-review, r1-f2)*

### Docs

- `docs/workplace.md`, *Transcripten*: een alinea over het transcript van een opgeruimde run. Het
  staat in het volume `claude-state`
  (`~/.local/share/containers/storage/volumes/claude-state/_data/<ProjectDir>/<sessie>.jsonl`). De
  eigenaar is een subuid, dus met de hand lees je het met `podman unshare cat …`. De gewone weg is
  agentsview, via de link in de Teruggegeven. Ook: Entire heeft geen record van een run zonder
  commit.
- `docs/tick.md`, regel 14 (de teruggave): `detail` met de laatste tekst, en de `transcript:`-regel.
- Waar `host.toml [dispatch]` beschreven staat (`docs/install.md`): de sleutel `transcript_url`.
- Een fragment in `changelog.d/`.

## Randvoorwaarden

- De repo is publiek. De laatste tekst en de link (met het tailnet-adres) komen in een openbare
  comment. Het tailnet-adres is van buiten niet bereikbaar; de link is opt-in per host. De laatste
  tekst is afgekapt op 300 tekens. Dit risico is geaccepteerd.
- De golden files in `internal/dispatch/testdata/decide/` leggen de invoer en de gewenste Actions
  vast, geen gerenderde body. De transcripten in de bestaande fixtures hebben geen `last_text`, dus
  `Detail` (omitempty) blijft daar leeg en verandert niets. Een nieuwe fixture met `last_text`
  bewijst `Detail` (ook met `last_text_at` vóór de start: dan geen `Detail`). De body test je in
  `internal/protocol` en de apply-tests. Een nieuw Action-veld krijgt `omitempty`, zodat de
  bestaande goldens niet veranderen. *(eigen keus na spec-review, r1-f6)*
- Raakt de wijziging wat `init` schrijft (`pack/`), dan geldt de dogfood-regel. Naar verwachting
  niet: er komt geen heading bij.
- No-go van de milestone: geen nieuwe controllerfunctie. Dit vult een bestaand veld van een
  bestaande comment.

## Buiten deze repo

- Issue in personal_ai_agent: de prefix `/home/corneel/.kenn/forge/worktrees` in
  `deploy/beelink/agentsview/config.toml` en de gedeployde kopie, met de waarschuwing over de
  eerste sync (3259 sessies naar de embeddings). Link terug naar #624, en de link naar dat issue
  op #624 (AC 5).
- Na de merge: `transcript_url` zetten in `host.toml` op de beelink, pas nadat de nieuwe binary daar
  staat. `LoadDispatch` weigert een onbekende sleutel onder `[dispatch]`
  (`internal/hostconfig/hostconfig.go`), dus een oudere binary stopt elke tick op die sleutel.
  Haal hem eerst weg voordat je de binary terugzet. Dit komt ook in de docs van de sleutel.
  *(eigen keus na spec-review, r1-f8)*

## Aan de bouwer

- Of de link een extra parameter van `RenderReturned` wordt of een optie-struct.
- De precieze vorm van de JSON-regel van een assistent-beurt in het transcript (`message.content[]`
  met `type: "text"`). Ga uit van een echt transcript of een bestaande testfixture, niet van
  aannames.
- Hoe het sjabloon van `host.toml` bij de applier komt (`env`), naar het patroon van de andere
  `[dispatch]`-sleutels.

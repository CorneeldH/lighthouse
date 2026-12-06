# Transcript in de Teruggegeven (#624) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Een 🤖 Teruggegeven uit een run met een gelezen transcript toont de laatste assistent-tekst (afgekapt) en, met een sjabloon in `host.toml`, een link naar het transcript in agentsview.

**Architecture:** `workplace.ReadTranscript` haalt de laatste assistent-tekst uit het hoofdtranscript (`scanWork`). `Decide` maakt daaruit in `runCtx.returned` twee nieuwe Action-velden: `Detail` (afgekapt) en `TranscriptURL` (kant-en-klaar, uit het nieuwe `Input.TranscriptURL`). `apply` geeft beide aan `protocol.RenderReturned`. Het sjabloon komt uit `host.toml [dispatch] transcript_url` via `decideInput`.

**Tech Stack:** Go (stdlib, `github.com/BurntSushi/toml`), golden fixtures in `internal/dispatch/testdata/decide/`.

**Spec:** [2026-11-29-issue-624-transcript-in-teruggegeven-design.md](../specs/2026-11-29-issue-624-transcript-in-teruggegeven-design.md)

## Global Constraints

- Artefacten (docs, commits, issue-comments, changelog) in het Nederlands; namen, comments en docstrings onder `internal/**` in het Engels (`code_language = "en"`).
- `reason:` verandert niet: geen tekst achter de reden, geen nieuwe reden-sleutels.
- Zonder `transcript_url` ziet de comment er precies zo uit als nu, op `detail` na: geen `transcript:`-regel, geen lege link.
- Een transcript dat de tick niet kan lezen laat de teruggave niet falen (`c.state.Transcript == nil` → geen `Detail`, geen link).
- Afkappen: witruimte samengevoegd tot enkele spaties, ten hoogste 300 runes, met `…` erachter als er meer was; gebroken op woordgrenzen bij ten hoogste 100 runes per regel.
- `detail` alleen als `LastTextAt` op of na `row.StartedAt` ligt.
- Link alleen als `c.state.Transcript != nil`, `row.Node == ""` en de host een sjabloon heeft.
- `transcript_url`: leeg is uit; anders begint het met `http://` of `https://` en bevat het `{session}`.
- Nieuwe JSON-velden krijgen `omitempty` (strings) of `omitzero` (`time.Time`): de 235 bestaande goldens veranderen niet.
- Alleen teruggaven via `runCtx.returned` krijgen `Detail`/link; `settleUnstartedFixPR`, `decide.go:585` (`reason_state_lost`), `decide.go:1554` (`reason_start_failed`), `returnOwnWork` en `returnStartFailed` blijven zoals ze zijn.
- Geen wijziging onder `pack/`: de dogfood-regel geldt niet. Draait `git status` na de taken toch iets onder `pack/` of `.claude/`, stop en meld het.
- Vóór elke commit: `lighthouse imports check` naast de test-gate.

## Review Focus

1. **Witruimte of een regeleinde in `transcript_url`** (`"http://x/{session}\nreason: x"`): dat zou regels in een openbare comment injecteren. Verwacht: een configfout die `dispatch.transcript_url` noemt. → test in Taak 2.
2. **Laatste tekst met ` ``` ` of `<sub>`**: de tekst mag het codeblok niet sluiten of een vals sessie-footer maken. Verwacht: `clean` maakt er `'''` en `&lt;sub&gt;` van. → apply-test in Taak 5.
3. **Meerbytetekens rond de grens van 300**: afkappen op bytes zou ongeldige UTF-8 geven. Verwacht: precies 300 runes plus `…`, geldige UTF-8. → test in Taak 4.
4. **Eén woord langer dan 100 runes** (een pad of URL in de tekst): verwacht een eigen regel, niet midden in het woord gebroken. → test in Taak 4.
5. **Sessie-id die geen `workplace.SafeSession` is** (leeg, of met `/`): invullen zonder escapen zou een kapotte of vreemde link geven. Verwacht: geen link, `Detail` wel. → test in Taak 4.

---

### Task 1: Laatste assistent-tekst in `workplace.Transcript`

**Files:**
- Modify: `internal/workplace/transcript.go` (`Transcript`, `work`, `scanWork`, `(*work).read`, `ReadTranscript`)
- Create: `internal/workplace/testdata/transcript/last-text/s.jsonl`
- Create: `internal/workplace/testdata/transcript/last-text-torn/s.jsonl`
- Create: `internal/workplace/testdata/transcript/last-text-none/s.jsonl`
- Create: `internal/workplace/testdata/transcript/last-text-subagent/s.jsonl` en `.../last-text-subagent/s/subagents/a1.jsonl`
- Test: `internal/workplace/transcript_test.go`
- Docs: `docs/workplace.md`, *Transcripten*, de alinea over `workplace.ReadTranscript` (nu rond regel 281)

**Interfaces:**
- Produces: `workplace.Transcript.LastText string` (json `last_text,omitempty`) en `workplace.Transcript.LastTextAt time.Time` (json `last_text_at,omitzero`). Task 4 leest beide.

De vorm van een assistent-regel, vastgesteld in een echt transcript van deze host (één contentblok per regel):

```json
{"type":"assistant","isSidechain":false,"timestamp":"2026-11-29T10:00:00.000Z","message":{"role":"assistant","content":[{"type":"text","text":"…"}]}}
```

Andere blokken zijn `{"type":"tool_use",…}` en `{"type":"thinking","thinking":"…"}`. Fixtures houden die vorm aan, compact geschreven (`"type":"assistant"` zonder spaties: `workMarks` zoekt die bytes).

- [ ] **Step 1: Schrijf de fixtures**

  - `last-text/s.jsonl`: user-regel; assistent-tekst `"eerste"` (10:01); assistent `tool_use` (10:02); user `tool_result` (10:03); assistent-tekst `"Laatste  tekst.\nTweede regel."` (10:04); assistent `thinking` (10:05); assistent `tool_use` (10:06); user-regel met een `tool_result` van ruim 70 KB (10:07; groter dan `tailWindow`, zodat de tekst buiten het staartvenster valt).
  - `last-text-torn/s.jsonl`: assistent-tekst `"heel"` (10:01), daarna een afgebroken assistent-tekstregel zonder slot (`{"type":"assistant","timestamp":"2026-10-24T10:02:00Z","message":{"content":[{"type":"text","text":"half`).
  - `last-text-none/s.jsonl`: user-regel, assistent `tool_use`, assistent `thinking`, assistent-tekst met alleen witruimte (`"  \n"`).
  - `last-text-subagent/s.jsonl`: assistent-tekst `"hoofd"` (10:01); `s/subagents/a1.jsonl`: assistent-tekst `"sub"` (10:30). Voeg in `s.jsonl` na 10:01 ook een regel `{"type":"assistant","isSidechain":true,…,"text":"zijspoor"}` (10:20) toe.

  Alle tijdstempels op 2026-10-24, RFC 3339 met `Z`.

- [ ] **Step 2: Schrijf de falende test**

```go
// TestReadTranscriptLastText takes the text of the newest assistant line of the main transcript
// that has a text block: tool_use, thinking, a blank text, a torn last line, a sidechain line and
// the subagent transcripts do not count, and a long tool_result after it does not push it out.
func TestReadTranscriptLastText(t *testing.T) {
	cases := []struct {
		dir, text, at string
	}{
		{"last-text", "Laatste  tekst.\nTweede regel.", "2026-10-24T10:04:00Z"},
		{"last-text-torn", "heel", "2026-10-24T10:01:00Z"},
		{"last-text-none", "", ""},
		{"last-text-subagent", "hoofd", "2026-10-24T10:01:00Z"},
		{"background-ended", "", ""}, // an existing fixture: assistant lines without message
	}
	for _, c := range cases {
		tr := read(t, c.dir, "s")
		if tr.LastText != c.text {
			t.Errorf("%s: LastText = %q, want %q", c.dir, tr.LastText, c.text)
		}
		var want time.Time
		if c.at != "" {
			want = at(t, c.at)
		}
		if !tr.LastTextAt.Equal(want) {
			t.Errorf("%s: LastTextAt = %v, want %v", c.dir, tr.LastTextAt, want)
		}
	}
}
```

  `LastText` is de tekst letterlijk (niet samengevoegd: afkappen hoort bij Task 4). Heeft één regel meer tekstblokken, dan worden ze met `"\n"` verbonden.

- [ ] **Step 3: Run de test, zie hem falen**

  Run: `go test ./internal/workplace/ -run TestReadTranscriptLastText -v`
  Expected: FAIL, compileerfout `tr.LastText undefined`.

- [ ] **Step 4: Implementeer**

  - `Transcript` krijgt `LastText` en `LastTextAt` met de tags uit *Interfaces* en een Engelse comment.
  - `work` krijgt `lastText string` en `lastTextAt time.Time`.
  - `scanWork(path string) (workScan, error)` met `type workScan struct { Background int; TurnOpen bool; LastText string; LastTextAt time.Time }`; `ReadTranscript` neemt de vier velden over. De bestaande comment van `scanWork` krijgt één zin over de laatste tekst.
  - In `(*work).read`, `case "assistant"`: decodeer `timestamp`, `isSidechain` en `message.content[]` (`type`, `text`) uit dezelfde regel; sla over bij `isSidechain` of als de samengevoegde tekst na `strings.TrimSpace` leeg is; anders overschrijf `lastText`/`lastTextAt`. `turnOpen` blijft zoals nu. Een regel die niet decodeert telt al niet (`json.Unmarshal` faalt, `read` keert terug).

- [ ] **Step 5: Run de package-tests**

  Run: `go test -race ./internal/workplace/...`
  Expected: PASS, ook `TestReadTranscriptBackground` en de kennforge-adapter.

- [ ] **Step 6: Docs**

  In `docs/workplace.md`, de alinea die met `` `workplace.ReadTranscript(dir, sessionID)` `` begint: noem `LastText` en `LastTextAt` (de tekst en tijd van de laatste assistent-regel van het hoofdtranscript met tekst; `tool_use`, `thinking` en subagenten tellen niet).

- [ ] **Step 7: Commit**

```bash
git add internal/workplace/ docs/workplace.md
git commit -m "feat(workplace): laatste assistent-tekst uit het transcript (#624)"
```

---

### Task 2: `[dispatch] transcript_url` in `host.toml`

**Files:**
- Modify: `internal/hostconfig/hostconfig.go` (`Dispatch`, raw struct en validatie in `LoadDispatch`)
- Test: `internal/hostconfig/hostconfig_test.go`
- Docs: `docs/tick.md`, *`[dispatch]` in `host.toml`* (regel 1187; de spec noemt `docs/install.md`, maar de `[dispatch]`-sleutels staan in `docs/tick.md`)

**Interfaces:**
- Produces: `hostconfig.Dispatch.TranscriptURL string`; `""` is uit. Task 5 leest het.

- [ ] **Step 1: Schrijf de falende tests**

```go
func TestLoadDispatchTranscriptURL(t *testing.T) {
	got, err := LoadDispatch(writeHost(t, "[dispatch]\ntranscript_url = \"http://100.76.126.126:8080/sessions/{session}\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.TranscriptURL != "http://100.76.126.126:8080/sessions/{session}" {
		t.Errorf("TranscriptURL = %q", got.TranscriptURL)
	}
	if d, _ := LoadDispatch(writeHost(t, "[dispatch]\n")); d.TranscriptURL != "" {
		t.Errorf("default TranscriptURL = %q, want empty", d.TranscriptURL)
	}
}
```

  En in `TestLoadDispatchInvalid` vier rijen met sleutel `dispatch.transcript_url`:
  `transcript_url = "ftp://x/{session}"`, `transcript_url = "http://x/sessions"`,
  `transcript_url = "http://x/{session} y"`, `transcript_url = "http://x/{session}\nreason: x"`.
  `transcript_url = ""` laadt zonder fout (in `TestLoadDispatchTranscriptURL` erbij).

- [ ] **Step 2: Run, zie falen**

  Run: `go test ./internal/hostconfig/ -run 'TestLoadDispatchTranscriptURL|TestLoadDispatchInvalid' -v`
  Expected: FAIL (`got.TranscriptURL undefined`).

- [ ] **Step 3: Implementeer**

  Raw-veld `TranscriptURL *string \`toml:"transcript_url"\``. Validatie in een functie `checkTranscriptURL(v string) error` naast `checkServeURL`, met deze meldingen:
  - `dispatch.transcript_url: %q does not start with http:// or https://`
  - `dispatch.transcript_url: %q has no {session}`
  - `dispatch.transcript_url: %q contains whitespace`

  Lege string: geen fout, `TranscriptURL` blijft `""`.

- [ ] **Step 4: Run de package-tests**

  Run: `go test -race ./internal/hostconfig/`
  Expected: PASS.

- [ ] **Step 5: Docs**

  In het `toml`-blok van *`[dispatch]` in `host.toml`*, na `answer_permissions`:
  `transcript_url = ""           # sjabloon met {session} voor de link in een 🤖 Teruggegeven, bv. "http://<agentsview>/sessions/{session}"; leeg: geen link`.
  Daaronder een alinea: de link staat alleen bij een teruggave uit een run met een gelezen transcript op deze host (niet op een node); een andere waarde dan leeg, `http(s)://…{session}…` zonder witruimte stopt tick met een fout die de sleutel noemt. En de waarschuwing uit de spec: een oudere binary kent de sleutel niet en stopt elke tick op `dispatch.transcript_url: unknown key`; zet hem pas na de nieuwe binary, en haal hem weg vóór je een oudere binary terugzet.

- [ ] **Step 6: Commit**

```bash
git add internal/hostconfig/ docs/tick.md
git commit -m "feat(hostconfig): [dispatch] transcript_url (#624)"
```

---

### Task 3: `transcript:`-regel in `protocol.RenderReturned`

**Files:**
- Modify: `internal/protocol/render.go:94-112`
- Modify (alleen de aanroep, `""` erbij): `internal/dispatch/apply.go:182,827,923,939,961`, `internal/dispatch/apply_test.go:2760,2780,2819`, `internal/protocol/legacy_twins_test.go:259,263,270`, `internal/protocol/render_test.go:28,34,62`
- Test: `internal/protocol/render_test.go`

**Interfaces:**
- Produces: `func RenderReturned(reason, session, transcriptURL, detail, language string) string`. `transcriptURL` komt direct na `session`, zoals de regels in de comment. Task 5 vult het op de plek van `KindReturn`.

- [ ] **Step 1: Schrijf de falende test**

```go
func TestRenderReturnedTranscript(t *testing.T) {
	url := "http://av.test/sessions/" + testSession
	got := RenderReturned("why", testSession, url, "d", "en")
	want := "🤖 Returned\nreason: why\nsession: " + testSession + "\ntranscript: " + url +
		"\n\n```\nd\n```\n\n<sub>session " + testSession + "</sub>"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	h, ok := ParseHeader(got)
	if !ok || h.Fields["reason"] != "why" || h.Fields["transcript"] != url || h.Session != testSession {
		t.Errorf("ParseHeader = %+v, %v", h, ok)
	}
}
```

- [ ] **Step 2: Run, zie falen**

  Run: `go test ./internal/protocol/ -run TestRenderReturnedTranscript -v`
  Expected: FAIL, compileerfout (te veel argumenten).

- [ ] **Step 3: Implementeer**

  Voeg de parameter toe; `"transcript: "+transcriptURL` komt als regel na `session:` als `transcriptURL != ""`. Werk de doc-comment bij (een lege `transcriptURL` laat de regel weg). Zet `""` op de nieuwe plek in elke aanroep uit *Files*; `apply.go:182` krijgt in Task 5 zijn echte waarden.

- [ ] **Step 4: Run de tests**

  Run: `go test -race ./internal/protocol/ ./internal/dispatch/`
  Expected: PASS, `TestRenderReturnedDetail` ongewijzigd groen.

- [ ] **Step 5: Commit**

```bash
git add internal/protocol/ internal/dispatch/apply.go internal/dispatch/apply_test.go
git commit -m "feat(protocol): transcript-regel in de Teruggegeven (#624)"
```

---

### Task 4: `Detail` en `TranscriptURL` in `Decide`

**Files:**
- Create: `internal/dispatch/lasttext.go`, test `internal/dispatch/lasttext_test.go`
- Modify: `internal/dispatch/decide.go` (`Input` r. 23-35, `Action` r. 132-191, `runCtx.returned` r. 833-837)
- Create: `internal/dispatch/testdata/decide/closecheck-return-last-text.json`
- Create: `internal/dispatch/testdata/decide/closecheck-return-last-text-before-start.json`
- Test: `internal/dispatch/decide_returned_test.go` (nieuw, package `dispatch`)

**Interfaces:**
- Consumes: `workplace.Transcript.LastText`, `.LastTextAt` (Task 1); `workplace.SafeSession` (`internal/workplace/carrier.go`).
- Produces:
  - `Input.TranscriptURL string` (json `transcript_url,omitempty`): het sjabloon van `host.toml`, `""` is uit.
  - `Action.Detail string` (json `detail,omitempty`): return, de afgekapte laatste tekst.
  - `Action.TranscriptURL string` (json `transcript_url,omitempty`): return, de link met de sessie ingevuld.
  - `func lastTextDetail(text string) string` met `const detailMaxRunes = 300`, `const detailLineRunes = 100`.

- [ ] **Step 1: Schrijf de falende test voor `lastTextDetail`**

```go
func TestLastTextDetail(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"collapses whitespace", "  a\n\tb  ", "a b"},
		{"wraps at 100", strings.Repeat("abcd ", 30),
			strings.Repeat("abcd ", 19) + "abcd\n" + strings.Repeat("abcd ", 9) + "abcd"},
		{"cuts at 300", strings.Repeat("abcd ", 100),
			strings.Repeat(strings.Repeat("abcd ", 19)+"abcd\n", 2) + strings.Repeat("abcd ", 19) + "abcd…"},
		{"long word own line", "kort " + strings.Repeat("x", 120) + " eind",
			"kort\n" + strings.Repeat("x", 120) + "\neind"},
		{"cuts runes", strings.Repeat("é", 400), strings.Repeat("é", 300) + "…"},
	}
	for _, c := range cases {
		got := lastTextDetail(c.in)
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("%s: invalid UTF-8", c.name)
		}
	}
}
```

- [ ] **Step 2: Run, zie falen**

  Run: `go test ./internal/dispatch/ -run TestLastTextDetail -v`
  Expected: FAIL (`undefined: lastTextDetail`).

- [ ] **Step 3: Implementeer `lastTextDetail` in `internal/dispatch/lasttext.go`**

  `strings.Fields` en samenvoegen met één spatie; meer dan 300 runes: de eerste 300 runes, rechts ontdaan van spaties, plus `…`. Daarna gretig breken: een woord gaat op de regel als de regel daarmee ten hoogste 100 runes is, anders op een nieuwe; een langer woord krijgt een eigen regel. Regels met `"\n"` verbonden.

- [ ] **Step 4: Run, zie slagen**

  Run: `go test ./internal/dispatch/ -run TestLastTextDetail -v`
  Expected: PASS.

- [ ] **Step 5: Schrijf de falende test voor `runCtx.returned`**

```go
// TestReturnedDetailAndLink: Detail from a last text of this run, the link only for a read
// transcript of a run on this host with a safe session and a template.
func TestReturnedDetailAndLink(t *testing.T) {
	const sid = "11111111-2222-4333-8444-555555555555"
	const tmpl = "http://av.test/sessions/{session}"
	start := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	link := "http://av.test/sessions/" + sid
	tr := func(text string, at time.Time) *workplace.Transcript {
		return &workplace.Transcript{LastText: text, LastTextAt: at}
	}
	cases := []struct {
		name, tmpl, node, session string
		tr                        *workplace.Transcript
		detail, url               string
	}{
		{"own host", tmpl, "", sid, tr("klaar.", start.Add(time.Hour)), "klaar.", link},
		{"text at start", tmpl, "", sid, tr("klaar.", start), "klaar.", link},
		{"text before start", tmpl, "", sid, tr("oud.", start.Add(-time.Minute)), "", link},
		{"text without time", tmpl, "", sid, tr("klaar.", time.Time{}), "", link},
		{"no text", tmpl, "", sid, tr("", time.Time{}), "", link},
		{"node", tmpl, "n1", sid, tr("klaar.", start.Add(time.Hour)), "klaar.", ""},
		{"no template", "", "", sid, tr("klaar.", start.Add(time.Hour)), "klaar.", ""},
		{"unsafe session", tmpl, "", "a/b", tr("klaar.", start.Add(time.Hour)), "klaar.", ""},
		{"no transcript", tmpl, "", sid, nil, "", ""},
	}
	for _, c := range cases {
		cx := runCtx{in: Input{TranscriptURL: c.tmpl},
			row:   runs.Row{ID: 5, SessionID: c.session, Node: c.node, StartedAt: start},
			state: RunState{Transcript: c.tr}}
		a := cx.returned("reason_no_handoff", "")
		if a.Detail != c.detail || a.TranscriptURL != c.url {
			t.Errorf("%s: Detail %q, TranscriptURL %q; want %q, %q", c.name, a.Detail, a.TranscriptURL, c.detail, c.url)
		}
		if a.Reason != "reason_no_handoff" || a.ReasonArg != "" {
			t.Errorf("%s: reason changed: %q %q", c.name, a.Reason, a.ReasonArg)
		}
	}
}
```

  Controleer vóór het schrijven dat `runs.Row` de velden `ID`, `SessionID`, `Node` en `StartedAt` heeft (zie `internal/runs/history.go`); pas de literal aan als een veld anders heet, niet de bewering.

- [ ] **Step 6: Schrijf de twee golden fixtures**

  Kopieer `testdata/decide/closecheck-restart-done-no-handoff-returns.json` twee keer.
  - `closecheck-return-last-text.json`: in `input` (top-level, naast `max_wait`) `"transcript_url": "http://agentsview.test/sessions/{session}"`; in `runs.5.transcript` `"last_text": "lighthouse forge leest lighthouse.toml niet in. De binary is dus ouder dan de repo."` en `"last_text_at": "2026-10-31T11:50:00Z"`. In de `return`-actie van `want`: `"detail"` met dezelfde tekst en `"transcript_url": "http://agentsview.test/sessions/11111111-2222-4333-8444-555555555555"`.
  - `closecheck-return-last-text-before-start.json`: idem, maar `"last_text_at": "2026-10-31T09:50:00Z"` (vóór `started_at` 10:00). `want`: de `return` met `transcript_url`, zonder `detail`.

- [ ] **Step 7: Run, zie falen**

  Run: `go test ./internal/dispatch/ -run 'TestReturnedDetailAndLink|TestDecideFixtures' -v`
  Expected: FAIL (compileerfout op `Input.TranscriptURL`; daarna `decode …: unknown field "transcript_url"`).

- [ ] **Step 8: Implementeer**

  Velden uit *Interfaces* met Engelse comments. In `runCtx.returned`, na de bestaande regel:

```go
if t := c.state.Transcript; t != nil {
	if t.LastText != "" && !t.LastTextAt.Before(c.row.StartedAt) {
		a.Detail = lastTextDetail(t.LastText)
	}
	if c.in.TranscriptURL != "" && c.row.Node == "" && workplace.SafeSession.MatchString(c.row.SessionID) {
		a.TranscriptURL = strings.ReplaceAll(c.in.TranscriptURL, "{session}", c.row.SessionID)
	}
}
```

  De doc-comment van `returned` noemt waarom: een hervatte run deelt sessie en transcript met een eerdere run; agentsview op deze host indexeert alleen het eigen volume.

- [ ] **Step 9: Run de package-tests**

  Run: `go test -race ./internal/dispatch/`
  Expected: PASS; alle 235 bestaande goldens ongewijzigd groen (geen bestaand bestand onder `testdata/decide/` aangepast: `git status --short internal/dispatch/testdata` toont alleen de twee nieuwe).

- [ ] **Step 10: Commit**

```bash
git add internal/dispatch/lasttext.go internal/dispatch/lasttext_test.go internal/dispatch/decide.go \
  internal/dispatch/decide_returned_test.go internal/dispatch/testdata/decide/closecheck-return-last-text*.json
git commit -m "feat(dispatch): laatste tekst en transcript-link in de teruggave (#624)"
```

---

### Task 5: Apply en tick: detail en link in de comment

**Files:**
- Modify: `internal/dispatch/apply.go:182` (`KindReturn`)
- Modify: `internal/cli/tick.go:912-916` (`decideInput`)
- Test: `internal/dispatch/apply_test.go` (`TestApplyReturnTranslates`, r. 865), `internal/cli/tick_test.go` (`TestDecideInputCarriesLimits`, r. 1168)

**Interfaces:**
- Consumes: `Action.Detail`, `Action.TranscriptURL`, `Input.TranscriptURL` (Task 4); `hostconfig.Dispatch.TranscriptURL` (Task 2); `RenderReturned(reason, session, transcriptURL, detail, language)` (Task 3).

- [ ] **Step 1: Schrijf de falende tests**

  Nieuwe rij in `TestApplyReturnTranslates`:

```go
{
	"nl with detail and transcript",
	Action{Kind: KindReturn, Repo: applyRepo, Issue: 7, Reason: "reason_no_handoff", SessionID: oldSession,
		Detail: "a ``` b <sub>x", TranscriptURL: "http://av.test/sessions/" + oldSession, Language: "nl"},
	"🤖 Teruggegeven\nreason: " + protocol.Heading("reason_no_handoff", "nl") + "\nsession: " + oldSession +
		"\ntranscript: http://av.test/sessions/" + oldSession +
		"\n\n```\na ''' b &lt;sub&gt;x\n```\n\n<sub>session " + oldSession + "</sub>",
},
```

  In `TestDecideInputCarriesLimits`: `cfg` krijgt `TranscriptURL: "http://av.test/sessions/{session}"`, `want` krijgt `TranscriptURL: "http://av.test/sessions/{session}"`.

- [ ] **Step 2: Run, zie falen**

  Run: `go test ./internal/dispatch/ -run TestApplyReturnTranslates -v && go test ./internal/cli/ -run TestDecideInputCarriesLimits -v`
  Expected: FAIL; de body mist `transcript:` en het codeblok, en `decideInput` mist `TranscriptURL`.

- [ ] **Step 3: Implementeer**

  `apply.go:182`: `protocol.RenderReturned(reasonText(a), a.SessionID, a.TranscriptURL, a.Detail, a.Language)`. `decideInput`: `TranscriptURL: cfg.TranscriptURL`. De andere `RenderReturned`-aanroepen in `apply.go` houden `""`.

- [ ] **Step 4: Run de tests**

  Run: `go test -race ./internal/dispatch/ ./internal/cli/`
  Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/dispatch/apply.go internal/dispatch/apply_test.go internal/cli/tick.go internal/cli/tick_test.go
git commit -m "feat(tick): laatste tekst en transcript-link in de Teruggegeven (#624)"
```

---

### Task 6: Docs en changelog

**Files:**
- Modify: `docs/workplace.md`, *Transcripten* (r. 254)
- Modify: `docs/tick.md`, de alinea onder de tabel van de run-uitkomsten die met *Apply voert de uitkomst uit* begint (r. 501)
- Create: `changelog.d/issue-624-transcript-teruggegeven.md`

- [ ] **Step 1: `docs/workplace.md`**

  Een alinea onder de lijst van *Transcripten*, na het punt over `software`: het transcript van een opgeruimde run staat nog in het volume `claude-state`, op de host onder `~/.local/share/containers/storage/volumes/claude-state/_data/<ProjectDir>/<sessie>.jsonl`; het volume gooit niets weg. De eigenaar is een subuid, dus met de hand: `podman unshare cat <pad>`. De gewone weg is agentsview, via de link `transcript:` in de 🤖 Teruggegeven (`[dispatch] transcript_url`, met een relatieve link naar `tick.md`); agentsview vindt de runs met de prefix `/home/corneel/.kenn/forge/worktrees` in `sync_include_cwd_prefixes` (personal_ai_agent). Entire heeft geen record van een run zonder commit, zoals een nacontrole.

- [ ] **Step 2: `docs/tick.md`**

  Bij *Een Teruggegeven post eerst*: een teruggave uit de run-uitkomsten (regels 5-19, via `runCtx.returned`) met een gelezen transcript zet de laatste assistent-tekst van de run in het codeblok (`detail`; samengevoegd, ten hoogste 300 tekens, regels van ten hoogste 100), alleen als die tekst van op of na `started_at` is. Met `[dispatch] transcript_url` staat er direct na `session:` een regel `transcript: <url>`, alleen voor een run op deze host. Teruggaven buiten de run-uitkomsten (startfout, eigen werk, `reason_state_lost`, de fix-pr-omzetting) houden de comment zonder beide.

- [ ] **Step 3: Changelog-fragment**

```markdown
---
type: added
---
Een 🤖 Teruggegeven uit een run toont de laatste tekst van Claude in die run, en met `[dispatch] transcript_url` in `host.toml` een link naar het transcript, bijvoorbeeld in agentsview (#624).
```

  Controleer het `type` tegen een bestaand fragment (`changelog.d/issue-375-inzet-kosten-tokens.md` gebruikt `added`).

- [ ] **Step 4: Check de links en imports**

  `md-link-check` draait bij elke write en blokkeert een dode of absolute link: los die meteen op.
  Run: `lighthouse imports check`
  Expected: exit 0.

- [ ] **Step 5: Commit**

```bash
git add docs/workplace.md docs/tick.md changelog.d/issue-624-transcript-teruggegeven.md
git commit -m "docs(tick): transcript van een teruggegeven run (#624)"
```

---

### Task 7: AC 1 en AC 5 op de forge

Geen code. Beide posts zijn uitgaand: toon de tekst eerst aan de gebruiker en post pas na akkoord.

- [ ] **Step 1: Besluiten als comment op #624 (AC 1)**

  Een comment in het Nederlands met de vier besluiten uit de spec, *Besluiten over de ontwerpvragen*, elk met reden (agentsview-prefix genoeg; lighthouse spiegelt niet zelf; Entire niets, alleen docs; de Teruggegeven toont laatste tekst en link). Link naar de spec op de branch.
  Run: `gh issue comment 624 --repo CorneeldH/lighthouse --body-file <bestand>`
  Expected: een comment-URL.

- [ ] **Step 2: Issue in personal_ai_agent (AC 5)**

  Met `/lighthouse-write-issue` als sjabloon: titel en body in het Nederlands. Inhoud: voeg `/home/corneel/.kenn/forge/worktrees` toe aan `sync_include_cwd_prefixes` in `deploy/beelink/agentsview/config.toml` en de gedeployde kopie; de test uit #624 (0 → 3259 sessies, sessie `2d2ce405…` gevonden); **waarschuwing**: de eerste sync stuurt alle 3259 sessies naar de embeddings, plan dat (kosten, tijd); link naar #624. Daarna: `transcript_url` in `host.toml` op de beelink zetten pas nadat de nieuwe lighthouse-binary daar staat.
  Run: `gh issue create --repo CorneeldH/personal_ai_agent --title … --body-file <bestand>`
  Expected: een issue-URL.

- [ ] **Step 3: Link op #624**

  Een korte comment op #624 met de URL uit Step 2 (of voeg hem toe aan de comment van Step 1 als die nog niet gepost is).

---

## Na de taken

- Volledige gate: `lighthouse gate go -- go test -race` en `lighthouse imports check`.
- `go run ./cmd/lighthouse init --upgrade` moet `No changes.` geven (er is niets onder `pack/` gewijzigd).
- Daarna `/lighthouse-write-pr`. AC 2 (transcript vindbaar in agentsview) hangt aan het issue in personal_ai_agent: de PR zegt dat in de Evidence-tabel.

# Naming and parsing in the user's own agent sessions (empirical, 2026)

## Parsing: loose vs strict reading of external data, and what it caused

### Method and coverage
- Sources: agentsview MCP (search_content substring/regex/semantic, get_messages) over Claude Code sessions in `lighthouse` and `personal_ai_agent`; Claude Code transcripts on disk (`~/.claude/projects/*/*.jsonl`, which only reach back to Oct 2026: 24 files from Oct, 6448 from Nov, 4633 from Dec); Codex rollouts on disk (`~/.codex/sessions/2026/`, 381 files since 2026-06-01, 135 of them mention lighthouse). agentsview `list_sessions agent=codex` returned 0 sessions, so Codex was read from disk with a Python script. The agentsview recall index is not built (`query_recall`: "recall index has not been built").
- Repo counts measured on `main` at 566ba6943 (2026-12-11).

### Takeaway
In this corpus, strict decoding is the norm for lighthouse's own config files, manifests and LLM verdicts. Agents (Opus 5.5 as planner/implementer) chose it themselves in specs and plans, and no pack instruction asks for it. The parsing defects that did occur came from silent acceptance: unknown keys ignored, nested keys not checked, `null` accepted as absent, an unmatched severity dropped. Reviewers caught these, more often Codex and adversarial Opus reviewers than the implementing agent. Strictness also caused breakage of its own, through version skew: a newer writer or an older strict reader made CI fail or stopped every scheduled run.

### Cited Findings
**Silent acceptance found by review (loose parsing → finding)**
- 2026-11-22, lighthouse, spec review of issue-19 (Opus subagent): `internal/config/config.go:581-620 (today unknown keys are ignored)`. Failure scenario: a user writes `md-links-check = "on"` (a typo) or names a component of a pack the repo does not use, and nothing reports it — [agent-aff56b0dbfd3cc833](http://100.76.126.126:8080/sessions/agent-aff56b0dbfd3cc833); parent session [35d97a38](http://100.76.126.126:8080/sessions/35d97a38-6fc5-42a9-b7d7-76132d49a908).
- 2026-11-22, lighthouse, a follow-up task in the same milestone: "Add a test in internal/packs that every `[calls]` key and every value is in `named()` … so a typo fails. Mutation: introduce a typo in pack/core/levels.toml" — [agent-ab370955b984dff68](http://100.76.126.126:8080/sessions/agent-ab370955b984dff68).
- 2026-11-01, lighthouse issue-183 (triage), Codex review (`gpt-5.6-sol`), verdict `fail`: "one invalid settings shape is silently accepted … unmarshalling directly into `map[string]string` treats `"env": null` as an absent value and accepts it." Proposed fix: "Decode `env` through `json.RawMessage` … reject any present non-object value" — `~/.codex/sessions/2026/11/01/rollout-2026-11-01T19-31-14-01a19861-487e-7de2-8c45-1bdce88d4b41.jsonl` (local file; no agentsview URL).
- 2026-11-21, personal_ai_agent (kaart loader), Codex review (`gpt-5.6-sol`): "The loader rejects unknown top-level component fields but does not validate keys inside `onderdeel.nl`. A typo such as `uitlg` therefore passes validation and silently removes the intended tooltip text" — `~/.codex/sessions/2026/11/21/rollout-2026-11-21T20-54-58-01a1ffad-1f4d-7800-ab04-194f5a88b10a.jsonl`. The agent made the top level strict and left the nested level loose.
- 2026-10-11, personal_ai_agent controller-config spec, Opus reviewer: "dacite is non-strict here: a typo'd top-level key (`spec_reveiw: false`) is ignored silently, and `plekken: 0` passes" — [agent-a7fa77ae7c765a78a](http://100.76.126.126:8080/sessions/agent-a7fa77ae7c765a78a).
- 2026-07-13, phase-55 opencode spike, Codex review: "The parser only matches `P1`–`P3`, so `[P0]` lines are silently ignored and the loop can label the PR `review-passed` despite a blocking issue" — `~/.codex/sessions/2026/07/13/rollout-2026-07-13T09-51-53-019f5a76-*.jsonl`. This is LLM output parsed loosely with a regex.
- 2026-10-10 (Codex, AgentsView config repo): stale docs state that "AgentsView silently accepts unknown keys", while v0.44.0 rejects unknown `[vector]` keys. The finding is about contradictory guidance on strictness, not a bug — `~/.codex/sessions/2026/10/10/` (rollout `…01a123b2…`).

**Strict decoding chosen by the agent (own initiative, in spec/plan/code)**
- 2026-11-01, lighthouse issue-120 triage plan, written by the agent: "Een `md.Undecoded()`-sleutel met prefix `controller.triage` is een fout" — [b3174f42](http://100.76.126.126:8080/sessions/b3174f42-5843-4ea5-92a5-5d215c4fa15f). The triage verdict from the LLM is decoded with `dec.DisallowUnknownFields()` on `env.StructuredOutput` — [b3e86b38](http://100.76.126.126:8080/sessions/b3e86b38-00c0-4ee1-bd17-5f734521d7bd), [f75a339e](http://100.76.126.126:8080/sessions/f75a339e-b9e5-49f5-a341-007d30a83aa1).
- 2026-11-17, workflow-pusher (issue-396), SDD controller on `claude-sonnet-5-5`. The brief asks for "strict verdict JSON: …elds, exact-case keys, duplicate keys ⇒ reject" — [280d6092](http://100.76.126.126:8080/sessions/280d6092-1c02-4a6c-8815-94e9355ebfa8).
- 2026-10-31 to 2026-11-20: test fixtures for dispatch decisions are decoded with `DisallowUnknownFields` (`internal/dispatch/decide_merge_test.go:26`), so a typo in a fixture fails the test. This shows up in at least 10 sessions, e.g. [873174b4](http://100.76.126.126:8080/sessions/873174b4-e86e-42e4-b947-74d4d2ffc117), [a37b7420](http://100.76.126.126:8080/sessions/a37b7420-2a9d-44da-a365-5dbf22add9ce).
- 2026-12-07, complexity baseline (issue-384), plan by the agent: "Gebruik de `toml.MetaData` van BurntSushi: `Undecoded()` vindt onbekende sleutels, `IsDefined` vindt ontbrekende" — [c3f9cfb1](http://100.76.126.126:8080/sessions/c3f9cfb1-e3ad-4d47-93a9-bea0f44ac6d8). Error contract: "`unknown section [golang]`, `unknown key go.cognitive_over15`, `missing key node.cyclomatic_over_10`" — [19284619](http://100.76.126.126:8080/sessions/19284619-cb44-46f5-98fc-9f4768930b9b). User-facing doc text: "Een typo als `cognitive_over15` wordt dus nooit stil genegeerd."
- 2026-12-08/09, vuln-scan (#615): "`case "vuln-scan.toml":` in de loader, strikt gedecodeerd (`md.Undecoded()` niet leeg = fout, zoals `guards.go`)". The agent copied an existing in-repo precedent — [1f094f0a](http://100.76.126.126:8080/sessions/1f094f0a-e306-4e76-b4c8-cdae62b18557), [d7692366](http://100.76.126.126:8080/sessions/d7692366-719c-463e-a5fb-20ea4f4c2bc8).
- 2026-08-23, personal_ai_agent quality ratchet, Opus reviewer: "`baseline.py` refuses zero-rules, unknown keys, typos, bools, negatives and dead `exclude` prefixes, so the *silent* variants are closed" — [agent-a705f42ed2b098556](http://100.76.126.126:8080/sessions/agent-a705f42ed2b098556).
- 2026-11-24, personal_ai_agent: a validator for drager v2 `unset`: "niet leeg, alleen namen, gesorteerd en uniek" — [d64f49aa](http://100.76.126.126:8080/sessions/d64f49aa-0360-445d-b6d6-e4755bef4d25).

**Strictness that caused breakage (version skew)**
- 2026-11-23, personal_ai_agent: "geplande lighthouse-runs starten nooit: forge_drager.py weigert drager v2 met unset". A strict consumer rejected a new contract version, which was fixed in PR #1816 ("accepteer lighthouse-drager v2 met unset") — [d64f49aa](http://100.76.126.126:8080/sessions/d64f49aa-0360-445d-b6d6-e4755bef4d25), [d0e5da91](http://100.76.126.126:8080/sessions/d0e5da91-9fb5-4afb-aaaf-d8644750215a).
- 2026-12-07/08, lighthouse dispatcher: an older binary "stopt elke tick op `dispatch.transcript_url: unknown key`", and the same holds for `dispatch.fault_alert_after`. The docs had to warn operators to set the key only after the new binary is installed — [10621918](http://100.76.126.126:8080/sessions/10621918-394a-45ff-b16e-ddea46a7c06d), [a45c8ed5](http://100.76.126.126:8080/sessions/a45c8ed5-8a6e-4e56-b1cf-3ed071a25225).
- 2026-12-10, lighthouse issue-796 spec (Opus 5.5): "CI draait nog de oude versie. Die weigert de sleutel (`unknown key node.repeated_strings`), en de PR blokkeert." The agent offered a/b/c and the user chose "a" (the hint names `init --upgrade` first; no version logic) — [7898713b](http://100.76.126.126:8080/sessions/7898713b-7c0c-4a23-bca5-3054bb9a73b7).
- Deliberate leniency next to strictness: the manifest has a second reader that "does not validate the units or reject unknown keys, so a manifest an older binary wrote still gives its ve[rsion]" (2026-12-09) — [d7692366](http://100.76.126.126:8080/sessions/d7692366-719c-463e-a5fb-20ea4f4c2bc8). In personal_ai_agent the agent likewise wrote `_laad_controller_blok`, documented as "Tolerante lezing" — [a43f94a6](http://100.76.126.126:8080/sessions/a43f94a6-3b01-4f69-be17-e46b0ea29c23).

**Repo state (measured 2026-12-11, `main` 566ba6943)**
- 11 non-test Go files in `internal/` decode strictly (`DisallowUnknownFields` or `Undecoded()`): manifest, repoconfig (+experiment, schedule), packs (+guards), hostconfig, triage/judgment, pusher/review, scheduled/mapplanned/corpus, created. Against that there are 228 non-test `json.Unmarshal`/`toml.Decode`/`NewDecoder` call sites. Strictness sits on owned config and LLM verdicts, not on forge/API responses.
- `map[string]any` appears 688 times in non-test Go. Most of these are in forge test servers (`forgetest/server.go` 86, `gitlabtest/server.go` 74). `internal/config/config.go` has 42, because it walks raw TOML by hand with `get/getTable/getString` and `checkSchema`, not a typed struct.

### Inferences
- The implementing agent (Opus/Sonnet 5.5) already picks strict decoding for top-level config without being told, and copies in-repo precedent ("zoals `guards.go`"). Its misses are partial: nested keys, `null` vs absent, enum/severity sets. Those were caught by an independent reviewer, not by the implementer.
- Codex was over-represented among the silent-acceptance findings: 3 of the ~7 distinct episodes, all graded low/fail.
- The most expensive parsing incidents in this corpus came from strictness combined with version skew (runs never starting, every tick stopping, CI blocking), not from loose parsing. Guidance that says only "reject unknown fields" would have made these worse. A rule needs the companion: a versioned contract, or a tolerant reader for data an older or newer binary wrote.
- No episode showed a production bug from TS `as any` / `JSON.parse(x) as T` or jq `// empty`. The regex search found no TS loose-cast hits in session text. That reflects a Go/Python-heavy corpus, not evidence of absence in TS.

### Gaps
- No red CI run or hook block was traced back to a loose parse. Hooks do not check parsing. Episodes come from review findings and live incidents only.
- Whether the 11-22 finding ("config.go unknown keys ignored") is fully fixed was not verified. `config.go` now has `checkSchema` (line 645), but it was not read in full.
- No count was made of how often implementers wrote loose parsing that went unflagged. That needs code-level sampling, not transcript search.
- agentsview has no Codex sessions indexed, and on-disk Claude transcripts start in Oct 2026. Earlier 2026 (Jun–Sep) is visible only through agentsview, which was queried by keyword only.

## Naming: corrections, review findings, inconsistent terms

### Takeaway
The user almost never corrects an agent's identifier names. The few naming interventions concern Dutch/English mixing (UI tab "Priotering", job "richting" → "direction"), which is the `code_language` rule. Reviewers rarely raise naming, and when they do, they grade it minor and often park it. The main automated naming pressure is the `code-language-check` hook. It blocks non-English names, but some of its blocks look like false positives (`lang`), and agents work around it.

### Cited Findings
**User corrections (on-disk human prompts, Oct–Dec 2026)**
- Of ~1395 distinct human prompts (deduplicated on the first 120 characters, excluding subagent hand-backs and pasted tags), 11 match naming terms (`naam|hernoem|rename|benaming|naming|terminologie…`). Only 2 correct a name an agent chose in code/UI. The rest are about milestone titles, people's names, a Tailscale hostname, or AC text. (Measured with a script over `~/.claude/projects/*/*.jsonl`.)
- 2026-11-22, lighthouse: "Ik zie ook dat 'Priotering' een tab-naam is. Dat slaat nergens op. Het is nu engels en nl door elkaar, maak het allemaal engels (ook berekend | prioriteit)" — [27ca18e3](http://100.76.126.126:8080/sessions/27ca18e3-726c-4b87-9820-cbedce36b310).
- 2026-11-22, lighthouse issue-372: "job moet trouwens engelstalige naam hebben: direction? niet richting" (typos in the original) — [2ec7960c](http://100.76.126.126:8080/sessions/2ec7960c-320e-40f5-b09a-310457a99773).
- 0 human prompts asked for stricter parsing or complained about lax parsing before 2026-12-11. On that day the user raised it as a research question ("Wat denk van tools als Pydantic en Zod en de concrete tips?") — [07373a5a](http://100.76.126.126:8080/sessions/07373a5a-7c5c-44ed-9101-6dffe198f7b5).

**Review findings on names (Claude reviewers)**
- 2026-12-07, lighthouse SDD: "parked: … misnamed test case …"; final report: "Het commentaar bij `mkdirFor` noemt de verkeerde naam." Left as a parked minor — [02e3f958](http://100.76.126.126:8080/sessions/02e3f958-d8c7-48a4-bbef-eef90a67e391).
- 2026-10-17, personal_ai_agent SDD: "`_bronze_args`-naam suggereert vlag", Task 3+4 minor, carried to Task 5 — [a45b3ea9](http://100.76.126.126:8080/sessions/a45b3ea9-29e6-4082-ac99-50967f894088). Same day: "M2 misnamed test … leave" — [ec08f48e](http://100.76.126.126:8080/sessions/ec08f48e-c362-40ff-90bf-44b8d635479e).
- 2026-10-03, personal_ai_agent: reviewer notes that `test_markerless_conversion_exception_uses_markdown` "has a misleading name" — [ff24ec66](http://100.76.126.126:8080/sessions/ff24ec66-7628-4e5f-96d9-023bc3ed16ac). A parameter was "called `obsidian_vault`. The tests call it by keyword, so the misleading name had become the documented calling convention. This PR renam[es]" it — [464b8c59](http://100.76.126.126:8080/sessions/464b8c59-2c93-4c1e-9972-f549b887fda7). This is the one case found where a bad name had spread into the API before anyone fixed it.
- 2026-11-07, lighthouse docs: a config key whose "key name is misleading; `is_local` only binds a socket" was documented rather than renamed — [116de4cd](http://100.76.126.126:8080/sessions/116de4cd-56be-4942-a9bb-e9aee56dd95f).
- Agent-initiated renames with a stated reason: a hook script was renamed "(eigen keuze: de oude naam klopt niet meer)" (2026-10-27/31) — [b060f020](http://100.76.126.126:8080/sessions/b060f020-d828-4dd6-bdca-c676a7ea4c82). A rename was declined for compatibility: "hernoemen is een migratie die dit issue niet nodig heeft" (2026-12-08) — [1f094f0a](http://100.76.126.126:8080/sessions/1f094f0a-e306-4e76-b4c8-cdae62b18557). A worktree branch was renamed to the `issue-<nr>-<slug>` rule (2026-12-10) — [7898713b](http://100.76.126.126:8080/sessions/7898713b-7c0c-4a23-bca5-3054bb9a73b7).

**Codex on naming**
- Across 381 Codex rollouts since 2026-06, a regex for naming findings (`misleading name|misnamed|naming|name suggests|inconsistent term…`) matched 1 passage. That passage was about GitHub label-rename events, not identifier naming. Over the same set, the parsing-strictness regex matched 6 passages (see the Parsing section). (Script over `~/.codex/sessions/2026/`.)

**Dutch/English mixing and the `code-language-check` hook**
- 11 on-disk transcripts (Oct–Dec 2026) contain a `code-language-check … is not English` block, on 5 distinct files:
  - `internal/complexity/baseline.go:64,78` and `complexity.go:5,9`, flagging `lang`, `Lang` and `LangGo`;
  - `internal/initcmd/initcmd.go:420`, flagging `lang`;
  - `internal/issuestate/state.go:1`, flagging the package comment "Package issuestate holds the deterministic rules of the issu…";
  - `internal/pusher/outcome.go:163`, flagging a comment that uses Dutch domain terms: "a Vraag, or a Teruggegeven".
  The `lang`/package-comment hits look like false positives. The `Vraag`/`Teruggegeven` hit is a real case of a Dutch domain term leaking into English code (the branch was `fix-pusher-teruggegeven`).
- A plan review predicted Dutch locals ("`uitkomst`/`reden` as locals") and noted that the hook "flags these names and blocks (exit 2) on files under `pack/**` and `tests/**`" (2026-11-01) — [fd54a673](http://100.76.126.126:8080/sessions/fd54a673-c791-4018-9602-9e7b90c524d0). Plans written in Dutch (`language = nl`) carry Dutch nouns into code.
- Agents route around the hook: golden files were named "deliberately without `.md` extension: code-language-check would block Dutch Markdown under internal/**" (2026-11-16) — [25bdeaa0](http://100.76.126.126:8080/sessions/25bdeaa0-238f-4722-81bb-d774587168b2). A brief says "avoid code-language-check flagged words" (2026-11-23) — [5a9de4e2](http://100.76.126.126:8080/sessions/5a9de4e2-75e0-414d-ba6b-8fa4a92618df).
- Briefs routinely restate the rule. Examples: "Code, namen, commentaar en tests in het Engels (`code_language = "en"` voor `internal/**`, `pack/**`)" — [acf225c1](http://100.76.126.126:8080/sessions/acf225c1-0e60-4bed-aa82-b1fa5163b959); "Alle vaste teksten zijn Engels (`code_language = en`…)" — [10621918](http://100.76.126.126:8080/sessions/10621918-394a-45ff-b16e-ddea46a7c06d).
- Mixed Dutch/English identifiers persist in personal_ai_agent: `_SOORT = dict(zip(protocol.KINDS, SOORTEN, strict=True))`, `_KIND = {soort: kind …}` (2026-10-24) — [c57a8e90](http://100.76.126.126:8080/sessions/c57a8e90-1056-485b-8cd9-4bb703e48152). The same code was in lighthouse on 2026-10-25 — [fa5caa2c](http://100.76.126.126:8080/sessions/fa5caa2c-200c-4b5c-8962-4bfca820de76).

### Inferences
- With modern agents and an explicit language rule plus a hook, naming problems in this corpus are mostly cross-language term drift (a Dutch artefact term vs an English code term for one concept), not vague names like `util/helper/manager`. No episode found a user or reviewer objecting to a vague generic name.
- Reviewers treat naming as low-value. Every naming finding found was minor, parked or documented around. Codex reviewers in this setup essentially never comment on names. Naming guidance aimed at reviewers would add noise unless it targets a specific failure: one concept with two terms, or a name that became API before it was fixed.
- The hook's false positives (`lang`) and the agents' workarounds (file extensions, "avoid flagged words") suggest that more automated naming enforcement has a real cost.

### Gaps
- No glossary/term-consistency episode was found (two English names for one concept within code). Searches for "inconsistent"/"glossary" produced nothing usable. That may be a real absence or a search limit.
- PR review comments on GitHub (roborev, human) were not searched. Only agent transcripts were.
- It was not verified whether the `lang`/`state.go:1` blocks were later judged false positives in-session.

## Instructions in force and whether agents followed them

### Takeaway
No lighthouse pack skill or rule mentions strict decoding, unknown-field rejection, Pydantic/Zod or general naming quality. The only binding naming instruction is `code_language`, enforced by the `code-language-check` hook. Strict parsing appeared anyway, driven by agent-written specs and plans and by in-repo precedent.

### Cited Findings
- `grep` over `pack/*/skills`, `pack/*/rules` and `AGENTS.md` for `DisallowUnknownFields|unknown key|Undecoded|strict decod|parse…boundary|extra=forbid|pydantic` returned 0 hits. Naming terms in skills appear only in unrelated senses ("names the count", "names a section"). Measured 2026-12-11 on 566ba6943.
- The AGENTS.md managed block carries: "With `[project] code_language` set, names, comments, docstrings, file names and everything under `code_language_paths` are English." This was shown in session diff review on 2026-12-08 — [c4a6c47c](http://100.76.126.126:8080/sessions/c4a6c47c-a576-471b-af27-9447213c51f7). Hook source: "code-language-check.sh … blocks a non-English comment, docstring or name in a written .py/…" (2026-11-08) — [39b20524](http://100.76.126.126:8080/sessions/39b20524-383e-4858-a92b-c9b58879404e).
- Strictness spreads by precedent. A plan says "strikt gedecodeerd … zoals `guards.go`" — [1f094f0a](http://100.76.126.126:8080/sessions/1f094f0a-e306-4e76-b4c8-cdae62b18557). Agents grep for `Undecoded` before designing a new loader ("Strikte lighthouse.toml-parsing bekijken").
- The test-standard style ("mutation check") was applied to config strictness: "Mutation: introduce a typo in pack/core/levels.toml → te[st red]" — [agent-ab370955b984dff68](http://100.76.126.126:8080/sessions/agent-ab370955b984dff68).
- Caveman/kort style: no episode found where terse style changed a name or a parsing choice. Briefs written in that style still restate `code_language`.

### Inferences
- Agents followed the hook-backed rule (`code_language`) and, where they could not, routed around it. For the parsing area, where there was no instruction, behaviour came from precedent plus review. A short instruction would mainly help close the partial-strictness gaps (nested keys, `null`, closed enums) and should name the version-skew exception.

### Gaps
- It cannot be established from transcripts whether the go-standard or python-standard skills were loaded in the sessions that chose strict decoding. Skill invocations were not counted.

## Models and harnesses involved

### Takeaway
Implementation and planning in this corpus are almost entirely Claude Code (Opus 5.5, with Sonnet 5.5 as SDD controller or subagent). Codex (mostly `gpt-5.6-sol`) appears as an adversarial reviewer. The visible difference is in what reviewers flag: Codex flags silent acceptance and essentially never naming. Claude reviewers occasionally flag names, as minor.

### Cited Findings
- Models in Codex rollouts since 2026-06 (count of `"model"` fields): `gpt-5.6-sol` 1212, `gpt-6-astra` 217, `gpt-5.5` 148, `codex-auto-review` 28, `gpt-6.2-sol` 16, `gpt-5.4-mini` 2. Both Codex parsing findings cited above ran on `gpt-5.6-sol`.
- Claude sessions cited run `claude-opus-5-5` (e.g. [7898713b](http://100.76.126.126:8080/sessions/7898713b-7c0c-4a23-bca5-3054bb9a73b7), [35d97a38](http://100.76.126.126:8080/sessions/35d97a38-6fc5-42a9-b7d7-76132d49a908)) and `claude-sonnet-5-5` as SDD controller ([280d6092](http://100.76.126.126:8080/sessions/280d6092-1c02-4a6c-8815-94e9355ebfa8)).
- Paired review is the usual setup: "Opus is klaar met zijn review. Ik wacht nog op Codex." (2026-11-22) — [35d97a38](http://100.76.126.126:8080/sessions/35d97a38-6fc5-42a9-b7d7-76132d49a908).
- No OpenCode sessions with relevant content were found. One Codex review on an "opencode spike" branch (2026-07-13) is the P0-parser finding.

### Inferences
- Because the implementer is Claude and the cross-family reviewer is Codex, "the agent does X well" in this corpus means Opus/Sonnet 5.5 as implementer. Codex's implementer behaviour on naming and parsing is not observable here.

### Gaps
- Not enough Codex-as-implementer or OpenCode sessions exist to compare harnesses on naming or parsing behaviour.
- agentsview does not index Codex sessions (`list_sessions agent=codex` returned 0), so Codex counts come from raw rollouts and keyword regexes. They are approximate, with possible false negatives.

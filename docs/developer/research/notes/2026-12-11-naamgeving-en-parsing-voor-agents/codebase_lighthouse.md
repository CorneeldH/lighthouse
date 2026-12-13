# Naming and boundary parsing in the lighthouse codebase (inventory)

Scope: read-only inventory of the lighthouse repo at commit `566ba6943` (main, 2026-12-11).
Citations are `path:line` relative to the repo root (written as code spans, not markdown links,
so the repo's md-link-check accepts them). Issues link to the GitHub repo
`CorneeldH/lighthouse`. Counts are from `grep` over non-test `.go` files in `cmd/` and
`internal/` (files ending `_test.go` excluded).

## 1. Boundaries: where external input is decoded, and how strictly

### Takeaway
Lighthouse decodes external input in roughly 100 non-test Go files. It decodes with
`encoding/json` and BurntSushi `toml` v1.6.0. Strict decoding is the exception: 13 call sites in
11 files (3 JSON `DisallowUnknownFields`, 10 TOML `Undecoded()` checks). The strict sites are
well-chosen: LLM output, pack declarations, the manifest, host `[dispatch]`/`[telemetry]` and
three controller tables. The main user config, `lighthouse.toml`, is not strict. A typo in a key
or table name is silently ignored (verified by experiment below). Validation right after decoding
does exist in many places: required fields, enums, ranges, regexes. So the codebase mostly does
"validate after decode into a typed struct", and partly does "parse into `map[string]any`, then
check types by hand".

### Cited Findings

**Counts (refines the earlier "~20 files / 13 strict calls")**
- `json.Unmarshal`: 155 calls in 85 non-test files. `json.NewDecoder`: 24 calls in 17 files. Source: `grep -rE 'json\.Unmarshal' --include=*.go cmd internal | grep -v _test.go`.
- `toml.Decode`/`DecodeFile`: 47 calls, plus `toml.Unmarshal` 2 calls (`internal/protocol/header.go:93`, `internal/lintcheck/golang.go:151`), in 31 files. Library: `github.com/BurntSushi/toml v1.6.0`, plus `gopkg.in/yaml.v3` (`go.mod`).
- Strict JSON, 3 sites: `internal/triage/judgment.go:266`, `internal/pusher/review.go:518`, `internal/scheduled/mapplanned/corpus.go:137`.
- Strict TOML (`md.Undecoded()` turned into an error), 10 sites in 8 files: `internal/manifest/manifest.go:84`, `internal/packs/guards.go:32`, `internal/packs/packs.go:667` and `:717`, `internal/hostconfig/hostconfig.go:251` and `:677`, `internal/repoconfig/repoconfig.go:378`, `internal/repoconfig/experiment.go:63`, `internal/repoconfig/schedule.go:48`, `internal/created/created.go:45`.
- So the earlier "13 strict-decoding calls" is exact: 3 + 10. "~20 files with decode calls" undercounts by a lot: about 100 files decode JSON or TOML.
- 25 of the 31 TOML-decoding files have no `Undecoded()` check. Examples: `internal/config/config.go:419`, `internal/usage/config.go:39`, `internal/projectconfig/projectconfig.go:40`, `internal/levels/levels.go:77`, `internal/pins/config.go:50`, `internal/direction/direction.go:179`, `internal/architecture/repo.go:65`, `internal/vulnscan/config.go:41`, `internal/codelang/check.go:195`, `internal/bashwrites/gates.go:168`, `internal/telemetry/prices.go:40`, `internal/complexity/baseline.go:56`. Some of these check unknown keys by hand instead. `internal/complexity/baseline.go:61` and `:113` return "unknown section" and "unknown key". The four `internal/scheduled/*/params.go` files do the same: `archscan/params.go:70`, `reflect/params.go:59`, `maprefresh/params.go:64`, `measurerecovery/measurerecovery.go:66`.
- `map[string]any` appears 688 times in 92 non-test files. Many of these build output, for example `hook.Result.Output map[string]any` (`internal/hook/hook.go:52`). They do not all decode input.

**Boundary 1: `lighthouse.toml`, read by several packages with different strictness**
- `internal/config/config.go:414-426` decodes the whole file into `map[string]any`. Then `get`/`checkType`/`checkSchema` check by hand the type of each key in `schema` (`config.go:428-449`, `:614-685`), and `checkEnums` checks three enums (`config.go:834-852`). `checkSchema` checks only keys that are in the schema (`config.go:665-683`). No code path rejects an unknown key or an unknown table. The function names `pyPath`/`pyRepr` (`config.go:385`) show that this reader is a port of the Python `config.py` (issue #104 cites `pack/core/lib/config.py` `SCHEMA`/`DEFAULTS`).
- `IsKnownKey`/`KindOf` exist (`config.go:236-271`). The comment says they are there "so a skill may name it". They are used by the `lighthouse config` CLI (`internal/cli/config.go:31`), not to validate the TOML file itself.
- **Experiment (verified, read-only, in a scratch repo).** The `lighthouse.toml` was: `[test_gate] comand = "make test"`, plus `[tset_gate] command = "x"`, plus `[review] roborev = "lokal"`. Result: the enum typo fails loudly (`key review.roborev must be 'local' or 'off', not 'lokal'`, rc 2). With the enum fixed, `lighthouse config test_gate.command` gives only `config: test_gate.command is not set`, rc 1. Neither the misspelled key nor the misspelled table is reported.
- Consequence of that typo: the commit-test-gate only adds the note `no test command configured, nothing was tested` (`internal/commitgate/gate.go:421-422`). The post step returns an empty result (`internal/commitgate/post.go:50-51`, `internal/hooks/committestgate.go:38-39`). go-standard says that rc 1 or an empty line from `lighthouse config test_gate.command` means "the repository has no test gate" (`pack/go/skills/go-standard/claude/SKILL.md:56-57`). So a typo turns the test gate off, and the only signal is a note.
- `internal/repoconfig/repoconfig.go:226-260` decodes the same file into a typed `rawFile`. It requires `[forge] repo` (`:236-238`), checks the `forge.kind` enum (`:239-241`) and fills defaults with `cmp.Or`. Unknown keys are rejected only under `[controller.triage]` (`:378-382`), `[[schedule]]` (`schedule.go:48-50`) and the experiment table (`experiment.go:63-65`). The same function checks that ints are ≥1 and that the regex compiles (`repoconfig.go:383-400`).
- `repoconfig.LenientTokenEnv` (`repoconfig.go:210-223`) is a deliberately lenient reader. Its comment says "a repo whose config is invalid … still names its token variable".
- Other partial readers of `lighthouse.toml`, each with its own anonymous struct and no unknown-key check: `internal/direction/direction.go:179`, `internal/architecture/repo.go:65`, `internal/vulnscan/config.go:41`, `internal/labelmigrate/files.go:34` and `:55`, `internal/codelang/check.go:195`, `internal/bashwrites/gates.go:168`. `internal/projectconfig/projectconfig.go` writes the file. Its header comment says "any unknown table stay[s]" (`projectconfig.go:4`).

**Boundary 2: `host.toml`, where the code contrasts strict and lax on purpose**
- `hostconfig.LoadDispatch`: "Unlike usage.LoadConfig an invalid value or an unknown key under dispatch is an error naming its key, because the tick must stop loudly on it. Keys outside dispatch are ignored." (`internal/hostconfig/hostconfig.go:232-235`, implemented at `:251-254`). `[telemetry]` is handled the same way (`hostconfig.go:660`, `:677-680`).
- `usage.LoadConfig`: "A key outside its range (threshold 1-100, TTL >= 0) falls back to its own default, not the whole table" (`internal/usage/config.go:23-27`, `:47-55`). So `halt_pct_session = 150` is silently replaced by 85. There is no unknown-key check.

**Boundary 3: pack declarations, the manifest, `created.toml`: strict, with a lenient escape on purpose**
- `packs.parseDetect` rejects unknown keys. It requires at least one rule and validates every pathspec: no absolute path, no `:` magic, no `..` (`internal/packs/packs.go:661-697`). `parseVulnScan` is "strictly: no unknown key, at least one lockfile" (`packs.go:710-723`). `parseRequires` decodes into `map[string]any` (`packs.go:726-735`).
- `manifest.Read` is strict: it rejects unknown keys (`internal/manifest/manifest.go:80-86`) and validates unit kinds and a hex digest regex (`:51`, `:88-91`). `manifest.ParseVersion` is deliberately lenient: "Unlike Read it does not validate the units or reject unknown keys, so a manifest an older binary wrote still gives its version" (`manifest.go:52-66`). This is an explicit tolerant-reader decision for versioning.

**Boundary 4: harness hook stdin JSON, lax on purpose with type checks on the needed fields**
- `hook.Payload` holds only `SessionID` plus `Raw []byte` (`internal/hook/hook.go:42-46`). Each hook decodes `Raw` itself.
- `bashwrites.preInput` decodes into `map[string]json.RawMessage`. It then requires `tool_input.command` and `cwd` to be strings and returns named errors ("tool_input.command is not a string") (`internal/bashwrites/pre.go:87-104`). It accepts a missing `session_id` but rejects one of the wrong type (`pre.go:107-116`). Unknown fields are ignored.
- `commitgate` decodes into `map[string]json.RawMessage` (`internal/commitgate/base.go:67-73`) and streams with `json.Decoder.Token` (`base.go:148-171`). An invalid payload gives `CouldNotCheck(InvalidPayload)` (`internal/hooks/committestgate.go:36`).
- `usageguard.BuildContext` decodes into `any`, then asserts types on `cwd` and `stop_hook_active`. An unreadable payload is treated as `stop_hook_active = true`: "An unreadable payload must not block at Stop: it would loop" (`internal/usageguard/context.go:54-72`). Identifiers are filtered by a regex (`context.go:46-50`, `runID.MatchString`).
- `hook.ExitUnknown`: "a gate that cannot check must not read as a pass" (`internal/hook/hook.go:29-30`). An unreadable `components.toml` makes every non-base hook report COULD NOT CHECK (`hook.go:72-73`).

**Boundary 5: LLM structured output, the strictest boundary**
- The triage judgment unwraps the `claude -p` envelope, requires `structured_output`, decodes with `DisallowUnknownFields` ("structured_output does not fit the schema"), then runs semantic checks: `checkRoute`, `checkRedundancy`, `checkPublished` (`internal/triage/judgment.go:255-285`).
- The pusher review verdict: a `strictShape` pre-check, then `DisallowUnknownFields`, then a `switch` on the verdict enum (`internal/pusher/review.go:514-530`). The review pair reports `"unknown field "+pyRepr(key)` (`internal/review/pair.go:626`).
- The map-planned result file: it must be a regular file, decoding uses `DisallowUnknownFields`, and data after the JSON object is rejected (`internal/scheduled/mapplanned/corpus.go:128-145`).

**Boundary 6: upstream tool output (claude `/usage`, Codex app-server, gh)**
- `usage.Parse` reads the text of `claude -p /usage` with regexes (`internal/usage/parse.go:29-31`, `:45-50`). Codex app-server JSON: required fields are checked through pointer types and named errors, for example "availableCount is missing or not a number" and "no rateLimits in the app-server answer" (`internal/usage/codex.go:288-301`, `:324-345`). Under another limit id the comment says: "Only the codex entry is parsed; an odd shape under another id is not our concern" (`codex.go:292`).
- gh/forge JSON: plain `json.Unmarshal` into typed structs or `RawMessage` pages (`internal/forge/project.go:198-209`, `internal/forge/pr.go:302-306`, `internal/forge/github.go:237`). No strict decoding.

**Python scripts in `pack/`**
- No pydantic, msgspec or attrs anywhere in `pack/` (grep finds nothing). The quality scripts use `@dataclass(frozen=True)` (`pack/python/scripts/quality/prcov.py:40`, `diffcov.py:35`, `prcov_issues.py:62`, `repeated_strings.py:28`, `baseline.py:51`). They decode with `json.loads` (`prcov_issues.py:90,152,328,360,444,478,516`; `ratchet.py:118,201,299`) and read fields with `.get("…")` (13 times in `ratchet.py`, 9 in `prcov_issues.py`).

### Inferences
- The codebase already holds the whole spectrum the "Parse, don't pray" talk describes: strict at LLM output, tolerant-reader on purpose for versioned files (`ParseVersion`) and loop-safety (usage gate). Each choice is often documented in a comment. What is missing is a *rule* that says when to be strict. Each author decides per file, and the user's main config file got the lax default.
- The cases that matter most for a guidance rule: (1) `lighthouse.toml` typos silently disabling a gate, (2) `usage.LoadConfig` silently coercing out-of-range values, (3) `lighthouse.toml` read by ~9 packages, each with its own struct. That is "validate in many places" rather than "parse once into a domain type".
- The repo's own good examples (`hostconfig.LoadDispatch` comment, `judgment.go`, `manifest.Read` vs `ParseVersion`) are concrete, local material for a skill.

### Gaps
- I did not audit each of the ~85 `json.Unmarshal` files for whether they validate after decoding. The categorisation above is by representative site, not exhaustive.
- I did not check the `web/` frontend (TypeScript) for API-response validation. Grep finds no `zod` or `valibot` in `web/package.json`.
- I did not open the transcript parsers (`internal/transcripts/transcripts.go`, `internal/telemetry/transcript/parse.go`, `internal/workplace/transcript.go`, `internal/turnroots/transcript.go`) to see how they handle unknown or changed fields.

## 2. Known defects or issues caused by loose (or too-strict) parsing

### Takeaway
No commit or issue names "silently ignored config key" as a defect. One clear upstream-format case exists (#782). It failed loudly, not silently, and stopped the dispatcher. One open issue (#828) proposes typed records that reject an unknown name. One closed issue (#552) is the opposite failure: parsing a human answer too strictly.

### Cited Findings
- #782 (closed): "Usage-meting leest de nieuwe /usage-uitvoer niet en zet de dispatcher stil". The server-side `/usage` output gained an extra `·` segment. `sessionRE`/`weekRE` in `internal/usage/parse.go` no longer matched. `usage-window.json` went stale, and the dispatcher brake stayed closed ("no run starts any more"). The acceptance criteria require the real new output as a fixture in `internal/usage/testdata`. — [#782](https://github.com/CorneeldH/lighthouse/issues/782). The current regex allows extra segments (`internal/usage/parse.go:29-30`).
- Follow-ups on the visibility of a failed measurement: #786 ("Een mislukte usage-meting toont haar fout in /api/usage en in de defer-reden") and #787. Seen in `gh issue list` output only; I did not read their bodies.
- #828 (open), "Getypeerde score-records in lighthouse.db". Acceptance criterion: "Een record met een onbekende naam of een waarde buiten het type wordt geweigerd". The issue also rejects "Een eventtabel met JSON-payloads". — [#828](https://github.com/CorneeldH/lighthouse/issues/828)
- #552 (closed): a pusher question counted only if the answer was literally `push`. Human answers such as `gepusht` or `ja, push maar` did the wrong thing. The fix is a classifier with a closed enum of three outcomes (`permit`, `pushed`, `other`), and it trusts git, not the text. — [#552](https://github.com/CorneeldH/lighthouse/issues/552)
- #793 (open): two transcript readers (own parser plus agentsview). "Een wijziging in een transcriptformaat is nu ons onderhoud." — [#793](https://github.com/CorneeldH/lighthouse/issues/793)
- `git log --grep` for `unknown key|typo|silently|strict|schema|genegeerd|unknown field|DisallowUnknownFields|Undecoded` finds only feature commits. No fix commit is about a silently ignored key. Commit `7d7b90786` ("fundament — configlezer…", #13) introduced the config reader.

### Inferences
- The `lighthouse.toml` typo risk is latent: I found no report of it. It is likely under-reported, because the symptom is "a gate that did nothing", which nobody sees.
- #782 shows the right reflex for upstream text: fail loudly, add a real fixture. It also shows the cost of a hard stop when the parsed output feeds a brake. That is relevant to the "strict vs lax" trade-off in guidance.

### Gaps
- I searched GitHub issues only with the listed keywords, 8 results per query. A defect described in other words may be missing.

## 3. Shell hooks and Python scripts: reading hook JSON, missing fields, COULD NOT CHECK

### Takeaway
The core hooks are now Go behind one shim, `pack/core/hooks/run.sh`. Language-pack hooks are bash with `jq` and defaults (`// empty`, `// false`). The rule across both is "not fail-open": a hook that cannot read its input says `COULD NOT CHECK`, and gates block. This is the repo's existing "parse, don't pray" analogue for hooks.

### Cited Findings
- `pack/core/hooks/` contains only `blocking`, `hooks.json` and `run.sh`. `run.sh` itself emits `COULD NOT CHECK` when it cannot find its directory, the repo root or `lighthouse`, or when the binary is too old (`pack/core/hooks/run.sh:20,24,136,154,168`).
- `pack/python/hooks/ruff-format-check.sh:8-12`: "NOT fail-open: without jq, with a payload that is not JSON, without uvx and ruff … nothing was checked; a silent exit 0 would read as 'the file is clean'. Every such exit is exit 2 with `ruff-format-check: COULD NOT CHECK — <reason>`". The implementation: `jq` missing gives cannot_check (`:27-28`). It extracts with `jq -r '.tool_input.file_path // empty'` and treats a jq failure as no payload (`:32-34`).
- `pack/python/hooks/ty-gate.sh:55-60` and `python-imports-gate.sh:42-47` require `jq git lighthouse`. They read `.stop_hook_active // false`.
- `jq` occurs in 36 files under `pack/`. The string `COULD NOT CHECK` occurs in 185 files under `pack/` and `internal/` (grep `-l` counts).
- The python-standard describes the convention: "When a hook cannot check … it says so with `COULD NOT CHECK` instead of passing silently" (`pack/python/skills/python-standard/claude/SKILL.md:188-189`).

### Inferences
- `// empty` plus an explicit "no file path means nothing to do" is lax about *unknown and missing* fields, which suits a harness payload that grows over time. It is strict about *not being able to read at all*. That split is a defensible tolerant-reader policy. It is nowhere stated as a general rule for agents writing new hooks or scripts.

### Gaps
- I did not read every pack hook (node, shell, powershell, expo) to confirm that each one is not fail-open.

## 4. What the existing standards say on naming, boundary parsing, Pydantic/strict, unknown keys

### Takeaway
Almost nothing. No standard skill (go, python, shell, test) and no `pack/core/instructions/AGENTS.md` rule mentions parsing at boundaries, Pydantic or strict mode, unknown keys, or identifier naming. Naming guidance exists in two places only. One is the *unit*-naming convention for skills, hooks and agents. The other is the `code_language` rule (English names). The `.lighthouse/headings.toml` table is a "one key per concept" mechanism, but for contract headings in artefacts, not for code.

### Cited Findings
- `pack/core/instructions/AGENTS.md:9`: "With `[project] code_language` set, names, comments, docstrings, file names and everything under `code_language_paths` are English". This is the only naming rule in the core instructions.
- `pack/core/skills/place-instruction/SKILL.md:214-226`: a name-shape table. Workflow skill: verb + object (`write-issue`). Standard: `<topic>-standard`. Hook: `<object>-gate` if it can stop the action, `<object>-check` if it only reports. Agent: `<object>-<occupation>`. A script check (check 14) enforces it for lighthouse hooks. "For a project's own hooks the convention is advice." This came from #142, commit `fe141493b` ("Naamgeving: skills als taak of standard, hooks als gate of check"). The issue's rationale: "`guard` vervalt, omdat het nu beide betekent" — [#142](https://github.com/CorneeldH/lighthouse/issues/142).
- `pack/core/skills/test-standard/SKILL.md:42`: "Mock boundaries and slow or non-deterministic collaborators". `:48`: "**No upstream behaviour.** Test your own boundary, not that a library does what it promises". `:50`: do not test a pass-through "unless it carries validation, a default, a derivation or a side effect". The `config` class row says "One test per value, including the default and a missing key" (`:88`). There is no unknown-key or typo case. The `pure-logic` row asks for edges "(empty, zero, malformed)" (`:84`).
- go-standard (`pack/go/skills/go-standard/claude/SKILL.md`, 187 lines), python-standard (`pack/python/skills/python-standard/claude/SKILL.md`, 207 lines) and shell-standard (`pack/shell/skills/shell-standard/claude/SKILL.md`, 187 lines) are KPI tables of commands plus measurement rules. A grep for naming, boundary, parse, pydantic, unknown, strict and validate finds only incidental hits, for example "parses without comments" (go-standard:121) and the shell `[shell] strict_dirs` setting (shell-standard:14).
- `pack/core/headings.toml:1-4`: "every heading that code or a skill reads as a contract, with one variant per language … A skill names a heading as `heading:<key>`". 191 table headers (`grep -c '^\['`). The core instructions enforce its use (`pack/core/instructions/AGENTS.md:11`).
- `internal/config/config.go:276-289`: `SchemaDump` exports schema, defaults and key lists as JSON. #104 built a configuration map from it, with a test that fails if a key is missing from the map — [#104](https://github.com/CorneeldH/lighthouse/issues/104). This is a single source of truth for config *names*. It is not used to reject unknown names.
- No glossary or terminology document exists. `grep -il 'glossar|woordenlijst|begrippenlijst|terminolog' docs` matches only the code-language specs and plans (`docs/developer/planning/specs/2026-10-24-codetaal-hook-design.md` and others), which are about language detection.

### Inferences
- A naming-and-parsing guidance would not duplicate anything. The nearest neighbours to extend or link are test-standard (boundary tests, config row), place-instruction (unit naming) and the headings table (one term per concept for artefacts).
- `IsKnownKey` plus `SchemaDump` already give lighthouse what it needs to reject or warn on unknown `lighthouse.toml` keys. This is an inference from the code: no issue proposes it.

### Gaps
- I did not read the `agents/` variants of the standard skills. I assume they mirror the `claude/` ones, because place-instruction check 11 catches unrecorded differences.

## 5. Naming: visible inconsistencies, vague names, negated booleans, linters

### Takeaway
Go naming is clean on the classic smells: no `util`/`helper`/`common`/`manager` packages, and only 3 negated bool fields. The visible inconsistencies are vocabulary ones. "guard" survives in package and config names after #142 retired it for hooks. One file (`lighthouse.toml`) has three package names for its readers and writers. There are four transcript readers. No linter enforces naming: golangci uses only the `standard` set, and the ruff blocking set has no `N` rules.

### Cited Findings
- **guard vs gate.** The hook `usage-gate` is implemented through package `internal/usageguard` (`internal/hooks/usagegate.go:58`). The hook `workflow-push-gate` uses package `internal/workflowguard` (`internal/hooks/workflowpushgate.go:13,190`). The config key is `[usage_guard] controller` (`internal/repoconfig/repoconfig.go:32,168,441`). #142 retired "guard" because "het nu beide betekent" — [#142](https://github.com/CorneeldH/lighthouse/issues/142).
- **One file, several package names.** `internal/config` reads `lighthouse.toml` as a map, `internal/repoconfig` reads it as a struct, and `internal/projectconfig` writes it. `internal/hostconfig` reads `host.toml`, but `internal/usage/config.go` reads `host.toml [usage]` separately (`usage/config.go:22-27`; `hostconfig.go:232-235` compares itself to it).
- **Transcript readers in four places:** `internal/transcripts/transcripts.go`, `internal/telemetry/transcript/parse.go`, `internal/workplace/transcript.go`, `internal/turnroots/transcript.go` (each has a JSON decode, per the grep listing). #793 acknowledges "twee lezers" next to agentsview.
- **Singular/plural package pairs:** `internal/hook` (the runtime, `hook.go:1-3`) and `internal/hooks` (the hook implementations). `internal/forge` and `internal/forgecache`.
- **Python-isms from the port:** `pyPath`, `pyRepr` (`internal/config/config.go:385`, `:838`; `internal/review/pair.go:626`).
- **Negated bools (non-test Go):** `DisableAllHooks` (`internal/cli/triage_judge.go:72`, mirrors Claude Code's external `disableAllHooks` key), `NoDependencySummary` (`internal/forge/forgetest/server.go:125`, a test fake), `NotMigrated` (`internal/telemetry/report/coverage.go:28`). Positive counter-example in config: `MilestonesOnly`, `WaitForNight` as `*bool`, with a nil default of true (`internal/repoconfig/repoconfig.go:371-372`).
- **Vague names:** no `internal/*` package matches `util|helper|common|misc|manager` (`ls internal`). `datadir` is specific (a data directory).
- **Linters:** `.golangci.yml` is 7 lines: `version: "2"`, build tags `e2e`/`canary`, `linters: default: standard`. There is no `revive` and no naming rule configured. The root `pyproject.toml` has no `[tool.ruff]` section. The python-standard blocking set is `E722,B006,F403,F811,B023,PT012,PGH003,PGH004` (`pack/python/skills/python-standard/claude/SKILL.md:38`): no `N` (pep8-naming) rules.

### Inferences
- Naming debt in lighthouse is about *one word per concept* (guard/gate; config/repoconfig/projectconfig/hostconfig; transcript×4), not about vague or negated identifiers. A naming skill that focuses on "consistency, domain terms, one term per concept" fits better than one on "avoid `data`/`helper`".
- The unit-naming table in place-instruction shows the project already accepts a name convention as an instruction backed by a script check (check 14). A code-identifier convention could use the same "prose rule + measurable part" split.

### Gaps
- `golangci-lint` v2 `standard` folds some staticcheck style checks in. I did not verify which ST naming checks run (Context7 or docs not consulted).
- This is not a full identifier audit, as requested. It gives examples only.

## 6. pack/node: is there a standard skill, and where would a validation idiom attach?

### Takeaway
No. `pack/node` has no `skills/` directory. Its instruction block is one line. Zod-style guidance has no existing home in node. It would need a new `node-standard` skill, or a language-neutral rule in core (test-standard or a new core standard).

### Cited Findings
- `pack/node/` contains `detect.toml`, `hooks/` (`hooks.json`, `node-complexity-gate.sh`, `node-imports-gate.sh`), `instructions/AGENTS.md`, `levels.toml`, `requires.toml`, `vuln-scan.toml` and `workflows/node-complexity.yml` (`ls -R pack/node`).
- `pack/node/instructions/AGENTS.md` is in full: "## Lighthouse: node / - Before a commit, run `lighthouse imports check` next to `[test_gate] command`." `pack/go/instructions/AGENTS.md` is the same apart from the heading.
- Packs with a standard skill: go (`go-standard`), python (`python-standard`), shell (`shell-standard`). Expo has only `refresh-expo-lockfiles`. Powershell has no skills (`ls pack/*/skills/`, `ls pack/powershell`).
- The naming convention for such a skill would be `<topic>-standard` (`pack/core/skills/place-instruction/SKILL.md:217`).

### Inferences
- Options, from least to most new surface. (a) A language-neutral "parse at the boundary" section in test-standard or in a new core standard, with per-language idioms: Go `DisallowUnknownFields`/`Undecoded`, Python Pydantic `extra="forbid"`/strict, TS Zod `.strict()`. (b) Add the idiom to go-standard and python-standard, and create a `node-standard`. Option (a) fits the existing pattern, where test-standard is "triggers on the work, not on the language".
- The lighthouse-internal fix candidates are separate from the agent-guidance question: unknown-key warning for `lighthouse.toml` via `IsKnownKey`, range errors in `usage.LoadConfig`, and one typed reader for `lighthouse.toml`. They could be issues in their own right.

### Gaps
- I did not check whether any repo that installs `pack/node` actually uses Zod or another validator. That is out of scope for this repo.

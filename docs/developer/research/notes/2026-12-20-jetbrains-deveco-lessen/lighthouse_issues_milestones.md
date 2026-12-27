# Lighthouse: open issues, milestones and strategy as of 2026-12-20

Scope: GitHub repo `CorneeldH/lighthouse`, read-only via `gh` on 2026-12-20. There are 88 open issues, 16 open milestones and 19 closed milestones. Issue and milestone titles are quoted in Dutch as written. Base URLs: issues `https://github.com/CorneeldH/lighthouse/issues/N`, milestones `https://github.com/CorneeldH/lighthouse/milestone/N`. The strategy lives in `docs/developer/strategie.md` (S1–S9) and the area "no's" in `docs/developer/areas/*.md`.

## Q1. Open milestones and recently closed milestones

### Takeaway
There are 16 open milestones. Most are in "shaping" or "parked" status and are about measurement, governance or organisation: telemetry and scores, decision points, the policy layer, isolation and security. Only a few are concrete build blocks. Priority is set in the milestone text (`Priority: N`) and through the milestone rank. No milestone has a due date.

### Cited Findings
Open milestones. "open/closed" counts issues. No milestone has a due date (`due_on` is null for all).

- **#5 "M4 — SURF Research Cloud als werkplek"** (0/0, no priority). Adds a SURF Research Cloud workspace as a run workplace. An entry criterion is "Toestemming om code van het project naar een externe LLM-API (Anthropic, OpenAI) te sturen". The pitch also flags running costs and credential rotation as risks. No-go: lighthouse never writes into a project's `AGENTS.md`/`CLAUDE.md` without consent. — [M #5](https://github.com/CorneeldH/lighthouse/milestone/5)
- **#13 "Kwaliteitspoorten per taalpack"** (0 open / 43 closed, Priority 1). Each language pack gets gates with canaries, a linter-wired check, a declared-imports check, complexity limits for Go/Node/Expo and periodic design metrics. The work is effectively done, but the milestone is still open. — [M #13](https://github.com/CorneeldH/lighthouse/milestone/13)
- **#14 "Explore/exploit: lighthouse stelt zichzelf bij"** (4/6, parked until telemetry has a week of data). Sets up controlled comparisons of model, lane and harness, each ending in a human decision. It makes Codex and OpenCode sessions a telemetry source. A control matrix per extra harness is required, because "Dezelfde instructietekst is geen bewijs van afdwinging". — [M #14](https://github.com/CorneeldH/lighthouse/milestone/14)
- **#15 "Isolatie: runs zonder toegang tot geheimen van de host"** (3/0, shaping). Asks whether a manipulated unattended run can read the `gh` keyring token, env files or other runs' worktrees. The direction is container mounts, a fine-grained run token and a canary. — [M #15](https://github.com/CorneeldH/lighthouse/milestone/15)
- **#20 "Contract per onderdeel: code opnieuw genereren uit haar contract"** (1/0, parked until #907). Tests whether a component can be regenerated from an explicit contract (intent, numbered obligations, tests) using flinch, as a way to keep intent after the merge. — [M #20](https://github.com/CorneeldH/lighthouse/milestone/20)
- **#21 "Gebruikerstest: de tweede gebruiker op de eigen opzet"** (3/2, Priority 2). A second user installs lighthouse alone, gets a first PR through the manual chain, then a `lighthouse tick` run. No-go: "Geen andere harness dan Claude Code". — [M #21](https://github.com/CorneeldH/lighthouse/milestone/21)
- **#25 "CLI eerst: elke handeling als CLI-commando"** (4/27, Priority 9). Every API operation gets a CLI command with `--json`, so agents can operate lighthouse. — [M #25](https://github.com/CorneeldH/lighthouse/milestone/25)
- **#26 "Beslispunten: een run vraagt, een losse beslisser kiest, een uitvoerder doet"** (6/3, shaping, Priority 6). Separates requester, decider and executor at every privileged step (push, merge, after a return, CI rerun). The decider is configurable per point: rule, agent, classifier or human. The default is today's behaviour. — [M #26](https://github.com/CorneeldH/lighthouse/milestone/26)
- **#27 "Registratie: elke harness en elk ketenonderdeel via OTel"** (8/0, shaping). Collects OpenTelemetry from Claude Code, Codex and OpenCode through a local collector into `lighthouse.db`. It strips personal data (`user.email`, account ids) and makes review costs measurable. — [M #27](https://github.com/CorneeldH/lighthouse/milestone/27)
- **#28 "Scores: getallen die meten wat ze beloven"** (4/4, shaping, Priority 7). Validates "Recovered" against a hand-labelled sample (kappa) and measures "Adopted" at merge. It cites GitHub Copilot's *addressed rate* and Cursor Bugbot's *resolution rate* as sharper benchmarks, and adds OTLP export without lock-in. — [M #28](https://github.com/CorneeldH/lighthouse/milestone/28)
- **#29 "Bewezen waarde: elk onderdeel laat zien wat het vangt"** (5/4, shaping). Frames agents as "ideale cargo-cultisten". Plans `log`-mode sensors, a "kokosnootaudit" of each gate, section, skill and test, and a stated purpose per gate. — [M #29](https://github.com/CorneeldH/lighthouse/milestone/29)
- **#30 "Schatten: per issue meten wat werk kost tegen wat we verwachtten"** (2/0, shaping). Plans three clocks per issue (developer time, agent time and cost, lead time), estimates at triage and DORA analogues. It cites METR 2025 ("19% trager terwijl ze dachten sneller te zijn") and DORA's "verification tax". — [M #30](https://github.com/CorneeldH/lighthouse/milestone/30)
- **#31 "Serve als werkblad: Bij mij, Intent en Bijsturen"** (8/12, Priority 5). Turns the UI into the human's workbench: what waits on me, strategy/intent, and steering components on/off with evidence, where each change becomes a PR. — [M #31](https://github.com/CorneeldH/lighthouse/milestone/31)
- **#32 "Security: lighthouse als dienst voor anderen"** (0/0, shaping). Plans a threat model for lighthouse as a service, release provenance verified by `self-update`, and an open-vs-closed decision for a hosted part. Triggered by the PostHog breach of December 2026. — [M #32](https://github.com/CorneeldH/lighthouse/milestone/32)
- **#34 "Woordenschat: één taal voor termen, catalogus en uitgangspunten"** (1/13, Priority 4). Delivers the glossary, a glossary template for adopting repos, enumerations checked against the pack, a catalogue and a check on quoted tenets. — [M #34](https://github.com/CorneeldH/lighthouse/milestone/34)
- **#35 "Policylaag: een organisatie stuurt lighthouse"** (5/0). An organisation (CEDA, ceferonl) steers its repos through a policy referenced in `lighthouse.toml`, with layers `pack-default < org optional < repo < org mandatory`. The organisation side (scaffold, catalogue, hook-manager, starters) goes to a separate "lighthouse enterprise". — [M #35](https://github.com/CorneeldH/lighthouse/milestone/35)

Recently closed milestones, all marked "- DONE":
- Closed 2026-12-19/20: #12 "Telemetrie: wat voegt elk onderdeel toe", #18 "Controller: betrouwbaar onbemand draaien", #33 "Herstel: rood en open criteria zonder extra mensronde" and #24 "Levende docs: kennis uit specs en reviews blijft bij de code". — [M #12](https://github.com/CorneeldH/lighthouse/milestone/12), [M #18](https://github.com/CorneeldH/lighthouse/milestone/18), [M #33](https://github.com/CorneeldH/lighthouse/milestone/33), [M #24](https://github.com/CorneeldH/lighthouse/milestone/24)
- Closed 2026-12-06 to 12-13: #22 "Platforms: groen op macOS en Windows", #23 "Controller: na een teruggave zelf verder", #19 "Veiligheidspoorten: kwetsbare dependencies en geheimen, publiek en privé", #9 "GitLab-forge", #16 "Statusmodel", #17 "Systeemoverzicht", #4 "M3 — Installeerbaar buiten de Beelink", #6 "Product: publiek, met releases, website en gidsen" and #8 "Werkplek-adapter zonder kenn-forge". — [M #19](https://github.com/CorneeldH/lighthouse/milestone/19), [M #6](https://github.com/CorneeldH/lighthouse/milestone/6), [M #4](https://github.com/CorneeldH/lighthouse/milestone/4)
- Earlier: #10 and #11 (lighthouse and the repo without Python), #7 "Kaarten", and #1–#3 (M0–M2). — [M #10](https://github.com/CorneeldH/lighthouse/milestone/10)

Open issues by milestone:
- 36 open issues have no milestone.
- The rest are spread as follows: Registratie 8, Serve 7, Beslispunten 6, Bewezen waarde 5, Policylaag 5, Explore/exploit 4, Scores 4, CLI eerst 3, Gebruikerstest 3, Isolatie 3, Schatten 2, Contract 1 and Woordenschat 1.
- Source: `gh issue list --state open` on [issues](https://github.com/CorneeldH/lighthouse/issues).

Strategy (`docs/developer/strategie.md`):
- **Diagnosis:** agents write the code; what limits an engineer is intent, taste, context, attention and telemetry.
- **Audiences, in order:** Corneel, a befriended developer, colleagues at CEDA, everyone.
- **Guiding policy:** trust built on measured, deterministic evidence; the human keeps instructions, configuration and promotion; the forge issue is the shared state; lighthouse delivers the capability and each repo applies it.
- **Deliberately not (S1–S9):**
  - S1 no product monitoring
  - S2 no hosting on SDP/SRC
  - S3 no second DB
  - S4 "Een tweede harness voor runs; Codex blijft reviewer"
  - S5 no own sandbox
  - S6 no automatic promotion of model, skill or config
  - S7 no third forge
  - S8 dispatcher Linux-only
  - S9 no upstream work on its own initiative
- Source: [strategie.md](https://github.com/CorneeldH/lighthouse/blob/main/docs/developer/strategie.md)

### Inferences
- The roadmap is heavy on making the process measurable and governable: milestones 26–30, 35 and 31. There is comparatively little on new harness or IDE reach.
- Milestone #13 looks complete (0 open) but is not closed. Milestones #5 and #32 hold a question without any issues.

### Gaps
- `due_on` is empty everywhere, so there is no timeline. Order comes only from the `Priority: N` lines and the UI milestone rank. The rank itself was not read; the API does not expose it in `gh`.

## Q2. Survey themes mapped to issues and milestones

### Takeaway
Themes (b), (c), (e), (f) and (g) are densely covered by issues and milestones. Theme (h) is covered only for Claude Code, Codex and OpenCode, and S4 deliberately keeps Codex a reviewer-only harness. JetBrains IDEs, Rust, workshops/training and developer code ownership/comprehension have no issue at all. Cursor and Copilot appear only as measurement benchmarks.

### Cited Findings

**(a) Agent guideline files (AGENTS.md/CLAUDE.md)**
- Lighthouse writes one managed block into `AGENTS.md` for every harness; `CLAUDE.md` imports it. Area no `meta/N1` forbids direction or status in always-loaded context. — [meta.md](https://github.com/CorneeldH/lighthouse/blob/main/docs/developer/areas/meta.md)
- #971 "Reden bij N1 van init bijwerken: Codex en OpenCode hebben nu ook plugins" (no milestone). It keeps rejecting a plugin in favour of copying files into the repo, for three reasons: no shared plugin format, a plugin lives per user rather than in the repo, and a plugin writes no `AGENTS.md` block. — [#971](https://github.com/CorneeldH/lighthouse/issues/971)
- #908 "praxis: besluit en kostenmeting van een LLM-review tegen de richtingsdocumenten" (Bewezen waarde). It would trial an LLM reviewer that checks code against "CLAUDE.md, AGENTS.md, whatever carries direction". It only counts and never blocks. — [#908](https://github.com/CorneeldH/lighthouse/issues/908)
- #966 aligns pack skills with superpowers 7.1.0. #967 splits 14 `SKILL.md` files of more than 20,000 bytes, because "elke aanroep laadt de hele skill". — [#966](https://github.com/CorneeldH/lighthouse/issues/966), [#967](https://github.com/CorneeldH/lighthouse/issues/967)
- #1011 "reflect: Lessen en kandidaten" turns recurring user instructions into skill or rule candidates. — [#1011](https://github.com/CorneeldH/lighthouse/issues/1011)
- #103 "Kaart per harness" includes "hoe `AGENTS.md` geladen wordt" per harness. — [#103](https://github.com/CorneeldH/lighthouse/issues/103)
- Related closed work:
  - #390 re-judged each rule of the core block. — [#390](https://github.com/CorneeldH/lighthouse/issues/390)
  - #849 checks the enumerations in instructions against the pack. — [#849](https://github.com/CorneeldH/lighthouse/issues/849)
  - #858 makes `init` seed a glossary template. — [#858](https://github.com/CorneeldH/lighthouse/issues/858)
- Milestone #29 no-go: "Geen regels in het altijd-geladen blok van `AGENTS.md`". — [M #29](https://github.com/CorneeldH/lighthouse/milestone/29)

**(b) Specs and verification for agents**
- Milestone #20 (contract per component, regeneration) and #907 (flinch pilot on one Go package). — [M #20](https://github.com/CorneeldH/lighthouse/milestone/20), [#907](https://github.com/CorneeldH/lighthouse/issues/907)
- Milestone #29:
  - #854 a log-mode hook counts weakened tests, loosened thresholds and `fix:` commits without a test. — [#854](https://github.com/CorneeldH/lighthouse/issues/854)
  - #853 the "kokosnootaudit". — [#853](https://github.com/CorneeldH/lighthouse/issues/853)
  - #620 mutation tests. — [#620](https://github.com/CorneeldH/lighthouse/issues/620)
  - #908 praxis. — [#908](https://github.com/CorneeldH/lighthouse/issues/908)
- #876 "Een beeld bij het schrijven en reviewen van een spec" (no milestone). — [#876](https://github.com/CorneeldH/lighthouse/issues/876)
- #966 point 1: the superpowers short path skips the spec, which conflicts with gate 4c expecting one. — [#966](https://github.com/CorneeldH/lighthouse/issues/966)
- #1015: first screenshot evidence for UI criteria. — [#1015](https://github.com/CorneeldH/lighthouse/issues/1015)
- #831: was an adopted review finding actually processed at merge? — [#831](https://github.com/CorneeldH/lighthouse/issues/831)

**(c) Work shifts to reviewing and correcting AI output; reluctance to delegate debugging and review**
- Milestone #26 Beslispunten. It makes "who decides" configurable per privileged step: rule, agent, classifier or human, with the human as default.
  - #812 push and merge of workflow changes on the contract
  - #813 merge of auto-generated PRs
  - #807 a merge step returned a PR needlessly
  - #1035 CI rerun as decision point `ci-rerun` (`flaky`/`red`/`human`)
  - #811 lessons from Archon
  - #877 "Meten hoe vaak de aanbevolen keuze wint, en beslisrecht per soort vraag": the user nearly always picks the recommended technical option, so the goal is fewer questions to the human
  - Sources: [M #26](https://github.com/CorneeldH/lighthouse/milestone/26), [#1035](https://github.com/CorneeldH/lighthouse/issues/1035), [#877](https://github.com/CorneeldH/lighthouse/issues/877)
- #1032 "Policy-tabel per route: autonomieniveau, bewijs en besluit per soort werk" (Explore/exploit). Levels `off/shadow/assist/contain/transact`, after Yegge's Counting House; a model earns a level with evals and a human signs. — [#1032](https://github.com/CorneeldH/lighthouse/issues/1032)
- #168 `auto_aanbevolen` is on hold. The evidence (51 sub-questions in paia) supports no category yet. — [#168](https://github.com/CorneeldH/lighthouse/issues/168)
- #643: variant `plan_review=codex` against the paired review, with a pre-registered hypothesis, budget and stop rule. — [#643](https://github.com/CorneeldH/lighthouse/issues/643)
- #855: measure whether agents ignore or silently fix "broken windows" outside the scope. — [#855](https://github.com/CorneeldH/lighthouse/issues/855)
- Milestone #30 cites DORA's "verification tax" of reviewing AI code. #852 measures developer attention per issue. — [M #30](https://github.com/CorneeldH/lighthouse/milestone/30), [#852](https://github.com/CorneeldH/lighthouse/issues/852)
- Closed milestone #33 "Herstel: rood en open criteria zonder extra mensronde" removed human rounds for red CI and open criteria. — [M #33](https://github.com/CorneeldH/lighthouse/milestone/33)

**(d) Loss of code ownership**
- Milestone #20 is framed around keeping intent after the merge. It cites Margheim ("A working codebase holds countless decisions and fixes that no spec captures") and Salkini ("The Contract holds the what. Teams learn the how."). — [M #20](https://github.com/CorneeldH/lighthouse/milestone/20)
- Related:
  - #874 Intent tab: strategy above the milestones. — [#874](https://github.com/CorneeldH/lighthouse/issues/874)
  - #875 layered explanation on the maps. — [#875](https://github.com/CorneeldH/lighthouse/issues/875)
  - #924 Archify for diagrams and walkthroughs. — [#924](https://github.com/CorneeldH/lighthouse/issues/924)
  - #501 periodic review of the direction documents. — [#501](https://github.com/CorneeldH/lighthouse/issues/501)
  - Milestone #34 glossary and catalogue. — [M #34](https://github.com/CorneeldH/lighthouse/milestone/34)
  - Closed milestone #24 "Levende docs". — [M #24](https://github.com/CorneeldH/lighthouse/milestone/24)
- "Eigenaarschap" appears only as an organisational setting: ownership from a stability level in CEDA OS (#965). That is delegated to lighthouse-enterprise. — [#965](https://github.com/CorneeldH/lighthouse/issues/965)

**(e) Concerns about autonomous agents: privacy/security, cost, governance, integration**
- Security and isolation:
  - Milestone #15 with #397 (shaping of the mounts), #181 (permission profiles per run) and #1036 (issue runs without a forge token; the tick pushes and opens the PR). — [M #15](https://github.com/CorneeldH/lighthouse/milestone/15), [#1036](https://github.com/CorneeldH/lighthouse/issues/1036)
  - Milestone #32: threat model and release provenance. — [M #32](https://github.com/CorneeldH/lighthouse/milestone/32)
  - Closed milestone #19: secret scan, vulnerability scan, Dependabot. — [M #19](https://github.com/CorneeldH/lighthouse/milestone/19)
- Privacy:
  - #822: the collector strips personal data. — [#822](https://github.com/CorneeldH/lighthouse/issues/822)
  - Milestone #27 DoD: "`lighthouse.db` bevat geen prompts en geen persoonsgegevens". — [M #27](https://github.com/CorneeldH/lighthouse/milestone/27)
  - M4 makes consent to send code to an external LLM API an entry criterion. — [M #5](https://github.com/CorneeldH/lighthouse/milestone/5)
- Cost:
  - #824: review costs from Codex OTel. — [#824](https://github.com/CorneeldH/lighthouse/issues/824)
  - #852: agent time and cost per issue. — [#852](https://github.com/CorneeldH/lighthouse/issues/852)
  - #908: praxis costs tokens. — [#908](https://github.com/CorneeldH/lighthouse/issues/908)
  - #158: usage-guard threshold per worktree. — [#158](https://github.com/CorneeldH/lighthouse/issues/158)
  - M4: the brake counts the workspace budget. — [M #5](https://github.com/CorneeldH/lighthouse/milestone/5)
- Governance: milestone #26, #1032, milestone #35, and S6 "automatische promotie … volgt op een menselijk besluit". — [strategie.md](https://github.com/CorneeldH/lighthouse/blob/main/docs/developer/strategie.md)
- Integration:
  - Milestone #25 CLI eerst. — [M #25](https://github.com/CorneeldH/lighthouse/milestone/25)
  - #795: T3 Code as cockpit, parked. — [#795](https://github.com/CorneeldH/lighthouse/issues/795)
  - #810: Paseo / OpenHands Agent Server as a workplace. — [#810](https://github.com/CorneeldH/lighthouse/issues/810)
  - #563: Orca workspaces. — [#563](https://github.com/CorneeldH/lighthouse/issues/563)
  - kenn-forge upstream defects #73, #77, #316. — [#316](https://github.com/CorneeldH/lighthouse/issues/316)

**(f) Organisational adoption: guidelines, workshops, tool choice, onboarding**
- Milestone #21 user test. — [M #21](https://github.com/CorneeldH/lighthouse/milestone/21)
  - #647 install by the second user with the guide, without help. — [#647](https://github.com/CorneeldH/lighthouse/issues/647)
  - #694 first PR through the manual chain. — [#694](https://github.com/CorneeldH/lighthouse/issues/694)
  - #695 first tick run without kenn-forge. — [#695](https://github.com/CorneeldH/lighthouse/issues/695)
- Milestone #35 policy layer: an organisation sets its defaults and mandatory rules once. — [M #35](https://github.com/CorneeldH/lighthouse/milestone/35)
  - #969 reference to a policy in `lighthouse.toml`. — [#969](https://github.com/CorneeldH/lighthouse/issues/969)
  - #972 optional and mandatory layers. — [#972](https://github.com/CorneeldH/lighthouse/issues/972)
  - #973 enforcement in `init`, `level-check` and CI. — [#973](https://github.com/CorneeldH/lighthouse/issues/973)
  - #974 external packs from the policy source. — [#974](https://github.com/CorneeldH/lighthouse/issues/974)
  - #975 init questions that follow the policy. — [#975](https://github.com/CorneeldH/lighthouse/issues/975)
- Graduated adoption:
  - #965 adds a setup level between light and standard, and a "secret-scan only" repo, mapped to the CEDA OS stability levels. — [#965](https://github.com/CorneeldH/lighthouse/issues/965)
  - #964 adds one button to pause all gates temporarily. — [#964](https://github.com/CorneeldH/lighthouse/issues/964)
- #891: pins for every repo, so adopted skills and tools show when they fall behind upstream. — [#891](https://github.com/CorneeldH/lighthouse/issues/891)
- Closed work: #88 agent-readable install guide, #497 onboarding without auto-memory, #92 SECURITY/CONTRIBUTING files. — [#88](https://github.com/CorneeldH/lighthouse/issues/88), [#497](https://github.com/CorneeldH/lighthouse/issues/497)

**(g) ROI: token use vs net time gain**
- Milestones #27 (OTel registration), #28 (validated scores), #30 (estimate vs actual) and #14 (explore/exploit); closed milestone #12 "Telemetrie". — [M #12](https://github.com/CorneeldH/lighthouse/milestone/12)
- Issues:
  - #852 three clocks: developer time, agent time and cost, lead time. — [#852](https://github.com/CorneeldH/lighthouse/issues/852)
  - #860 DORA analogues: PR size vs Recovered, revert share, recovery time. — [#860](https://github.com/CorneeldH/lighthouse/issues/860)
  - #829 validate Recovered. — [#829](https://github.com/CorneeldH/lighthouse/issues/829)
  - #831 Adopted at merge. — [#831](https://github.com/CorneeldH/lighthouse/issues/831)
  - #833 OTLP export. — [#833](https://github.com/CorneeldH/lighthouse/issues/833)
  - #832 agentsview signals as a score. — [#832](https://github.com/CorneeldH/lighthouse/issues/832)
  - #793 and #821–#827 OTel ingest, collector and fallback. — [#821](https://github.com/CorneeldH/lighthouse/issues/821)
  - #946 telemetry timeline. — [#946](https://github.com/CorneeldH/lighthouse/issues/946)
- Milestone #30 explicitly rejects gut feeling as an estimation source (METR 2025). — [M #30](https://github.com/CorneeldH/lighthouse/milestone/30)
- S1 keeps measurement to lighthouse's own delivery process, not product usage. — [strategie.md](https://github.com/CorneeldH/lighthouse/blob/main/docs/developer/strategie.md)

**(h) Multi-harness / multi-tool**
- Policy:
  - One instruction file (`AGENTS.md`) for Claude Code, Codex and OpenCode. Hooks run only in Claude Code. — [AGENTS.md](https://github.com/CorneeldH/lighthouse/blob/main/AGENTS.md)
  - S4: no second harness for runs; Codex stays reviewer. — [strategie.md](https://github.com/CorneeldH/lighthouse/blob/main/docs/developer/strategie.md)
- Issues:
  - #389 "Multi-harness: eerste slice met Codex of OpenCode als traject-bron en een controlematrix" (blocked, needs session). It also names Gemini CLI. — [#389](https://github.com/CorneeldH/lighthouse/issues/389)
  - #103 "Kaart per harness: Claude Code, Codex en OpenCode" (blocked-external). — [#103](https://github.com/CorneeldH/lighthouse/issues/103)
  - #971 plugins per harness. — [#971](https://github.com/CorneeldH/lighthouse/issues/971)
  - #977 record Codex sessions in Entire. — [#977](https://github.com/CorneeldH/lighthouse/issues/977)
  - #824 Codex review cost. — [#824](https://github.com/CorneeldH/lighthouse/issues/824)
  - #643 Codex as the only plan reviewer. — [#643](https://github.com/CorneeldH/lighthouse/issues/643)
  - Milestone #27 OTel for all three harnesses. — [M #27](https://github.com/CorneeldH/lighthouse/milestone/27)
- Milestone #21 explicitly excludes other harnesses than Claude Code for the user test. — [M #21](https://github.com/CorneeldH/lighthouse/milestone/21)
- Cursor and GitHub Copilot appear only as metric benchmarks (Bugbot resolution rate, Copilot addressed rate) in #831 and milestone #28. — [#831](https://github.com/CorneeldH/lighthouse/issues/831), [M #28](https://github.com/CorneeldH/lighthouse/milestone/28)
- "JetBrains" and "IntelliJ" return zero hits in open issue bodies and in an all-state issue search. — [issue search](https://github.com/CorneeldH/lighthouse/issues?q=JetBrains)

**(i) Small vs large organisations / enterprise**
- Audiences are explicitly small-first: Corneel, a friend, CEDA colleagues, then everyone. — [strategie.md](https://github.com/CorneeldH/lighthouse/blob/main/docs/developer/strategie.md)
- Organisation-scale features:
  - Milestone #35 provides the policy seam. — [M #35](https://github.com/CorneeldH/lighthouse/milestone/35)
  - Scaffold, catalogue, repo relations, hook-manager and starters are deliberately placed in a separate `CorneeldH/lighthouse-enterprise` repo (per #965 and the milestone #35 no-gos). — [#965](https://github.com/CorneeldH/lighthouse/issues/965)
- Milestone #32 holds the future hosted-service question: subscription, then setup and maintenance. — [M #32](https://github.com/CorneeldH/lighthouse/milestone/32)
- M4 targets SURF Research Cloud, the Dutch research and education cloud. — [M #5](https://github.com/CorneeldH/lighthouse/milestone/5)

**(j) Languages**
- Packs in the repo: `core, expo, go, node, powershell, python, shell` (directory listing of `pack/`). Milestone #13 notes that only the Python pack had the complexity limit at first. — [M #13](https://github.com/CorneeldH/lighthouse/milestone/13)
- Open language issues:
  - #970 Biome as the Node/TypeScript linter. — [#970](https://github.com/CorneeldH/lighthouse/issues/970)
  - #580 a Unity/C# pack for the second user (blocked-external). — [#580](https://github.com/CorneeldH/lighthouse/issues/580)
  - #1041 and #1042 pack bugs (scripts under the repo linters; the imports gate on pre-existing debt). — [#1042](https://github.com/CorneeldH/lighthouse/issues/1042)
  - #620 mutation tests. — [#620](https://github.com/CorneeldH/lighthouse/issues/620)
- No Rust pack and no Rust issue. Keyword hits for "Rust" were false positives (e.g. inside "trust"); #1032, #811 and #316 are not about Rust.

### Inferences
- **Supplement or enrich an existing issue or milestone:**
  - (c) → milestone #26 and #877/#1032
  - (g) → milestones #27, #28, #30
  - (e) → milestones #15, #32, #35
  - (f) → milestones #21, #35 and #965
  - (a) → #908/#971/#103
  - (b) → milestones #20 and #29
- **Explicit choice needed (no issue exists):**
  - JetBrains IDEs, Cursor and Copilot as harness targets. Currently they are implicitly out, via S4 and the Claude-Code-only hooks.
  - Rust pack.
  - Workshops/training as an adoption vehicle.
  - Developer comprehension/ownership of agent-written code, as distinct from intent preservation in milestone #20.
  - A data-handling or privacy policy for sending code to model providers. It exists only as M4's entry criterion and as PII stripping in telemetry.
- S4 is the strongest existing "deliberately not" that touches the survey's multi-tool finding. A writer would need to argue for revising S4, or for reaffirming it explicitly.

### Gaps
- Bodies were read truncated (about 1,300 chars) for 37 issues. The full acceptance criteria of #389, #1032, #965 and #964 may hold more detail.
- Closed issues were sampled by keyword search only, not exhaustively.

## Q3. Issues on strategy, positioning, enterprise, telemetry/ROI, onboarding, governance, security/privacy, other harnesses or JetBrains

### Takeaway
All of these categories except JetBrains have issues or milestones; see Q2. Strategy and positioning work runs through the direction documents and their tooling rather than through a positioning issue.

### Cited Findings
- **Strategy and positioning:**
  - #874 shows strategy, tenets and areas in `serve`. — [#874](https://github.com/CorneeldH/lighthouse/issues/874)
  - #501 is a scheduled job `direction` that periodically reviews the direction documents. — [#501](https://github.com/CorneeldH/lighthouse/issues/501)
  - Milestone #32 holds the open-vs-closed-source decision for a hosted part. — [M #32](https://github.com/CorneeldH/lighthouse/milestone/32)
  - No issue covers market positioning versus other tools.
- **Prior research documents** live in `docs/developer/research/` (2026-12-09 to 12-20). Topics: agent workplaces and strategy, quality telemetry of coding agents, Pragmatic Programmer lessons, Yegge lessons, Temporal/Counting House. Several milestones (#29, #30) and issues (#854, #855, #860, #1032) cite them as their source. — [research dir](https://github.com/CorneeldH/lighthouse/tree/main/docs/developer/research)
- **Telemetry, governance, security, onboarding and other harnesses:** see Q2 (e), (f), (g) and (h).
- **JetBrains:** no hits. — [issue search](https://github.com/CorneeldH/lighthouse/issues?q=JetBrains)

### Inferences
- The survey's adoption and ROI angle matches lighthouse's own focus on measurement. The survey can serve as external evidence in milestone #30 and #28 texts, which already cite METR, DORA, GitHub and Cursor.

### Gaps
- None beyond Q2.

## Q4. Labels and board fields that signal priority or direction

### Takeaway
Priority is signalled through the milestone text (`Priority: N`), the milestone rank in the UI and the `3-*` blocking labels. The board's Priority field (P0/P1/P2) is defined but unused.

### Cited Findings
- **Milestone priorities in the descriptions:**
  - #13 = 1
  - #21 = 2
  - #34 = 4
  - #31 = 5
  - #26 = 6
  - #28 = 7
  - #25 = 9
  - The others have none.
  - Source: [milestones](https://github.com/CorneeldH/lighthouse/milestones)
- **Status markers in the milestone text:**
  - "Geparkeerd": #14 and #20.
  - "shaping": #15, #26, #27, #28, #29, #30, #32.
  - Source: [milestones](https://github.com/CorneeldH/lighthouse/milestones)
- **Labels** — [labels](https://github.com/CorneeldH/lighthouse/labels)
  - State labels:
    - `3-needs-session` ("Corneel moet denken"): 32 open issues
    - `3-blocked-issue`: 21 open issues
    - `3-blocked-external`: 9 open issues
    - `3-needs-action`: also exists
  - Area labels: `2-area:core|packs|init|dispatcher|server|usage|product|meta`.
  - `loop` marks changes to the chain.
- **Project "Lighthouse" (#2)** has the fields:
  - Status: On hold / To do / In progress / Controller / Done
  - Priority: P0 / P1 / P2
  - Of the 88 non-Done lighthouse items: 82 are "To do", 6 are "Controller" (#854, #872, #994, #1004, #1033, #1038), and none has a Priority value.
  - Source: `gh project item-list 2 --owner CorneeldH`, [project](https://github.com/users/CorneeldH/projects/2)
- `meta/N2`: "Een roadmapdocument; de milestones in hun rangorde zijn de roadmap". — [meta.md](https://github.com/CorneeldH/lighthouse/blob/main/docs/developer/areas/meta.md)

### Inferences
- A new survey-driven proposal should land as a milestone pitch, or as an issue under an existing milestone with a rank. It should not be a roadmap doc, because `meta/N2` forbids one. A "deliberately not" choice belongs in `strategie.md` (S-number) or in an area's N-list.

### Gaps
- The milestone rank order from the UI (`milestone_ranks.go`) was not read, so the relative order of milestones without `Priority:` lines is unknown.

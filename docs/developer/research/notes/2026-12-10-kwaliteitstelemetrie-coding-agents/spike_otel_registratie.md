# Spike: OTel als registratielaag voor lighthouse (2026-12-10)

Vraag: kan lighthouse de registratie van harness-sessies (kosten, tokens, tools, timing) uit OTLP halen in plaats van uit transcripts, met de ketenkoppeling (issue, ketenonderdeel, run) aan de bron? En hoe werkt dat voor interactieve sessies die lighthouse niet zelf start?

Opzet: lokale `otelcol-contrib` 0.155.0 met een OTLP-ontvanger (HTTP op `127.0.0.1:14318`) en drie `file`-exporters (logs, metrics, traces als OTLP/JSON-regels). Een wegwerprepo op branch `issue-999-spike` met een projectskill `spike-review` en twee projecthooks (`SessionStart`, `PreToolUse` op `Skill`) die hun stdin wegschrijven. Alles in de scratchpad, niets in de lighthouse-repo.

Versies: Claude Code 2.1.337, Codex CLI 0.174.0, OpenCode 1.17.13.

## Resultaten

| Vraag | Claude Code 2.1.337 | Codex 0.174.0 | OpenCode 1.17.13 |
|---|---|---|---|
| OTLP naar eigen collector | ja, via `env` in settings | ja, via `-c otel.*`-overrides | ja, via `OTEL_EXPORTER_OTLP_ENDPOINT` |
| `OTEL_RESOURCE_ATTRIBUTES` komt mee | ja, op elke logregel, metric en span | ja, als resource-attribuut | ja, als resource-attribuut |
| Inkomende `TRACEPARENT` wordt parent | ja: `claude_code.interaction` hangt onder de meegegeven span | ja: `codex.exec`, `turn/start` e.a. hangen eronder | nee |
| Eigen span-attributen | n.v.t. | `otel.span_attributes` komt op alle spans | niet getest |
| Kosten in USD | ja, `cost_usd` op `api_request` | nee, alleen tokens (`gen_ai.usage.*` op `handle_responses`, `codex.turn.token_usage`) | niet getest (model-aanroep faalde) |
| Tokens per aanroep | ja, incl. cache (eigen namen, geen `gen_ai.usage.*` op events) | ja, `gen_ai.usage.*` (huidige semconv-namen) | niet getest |
| Skillnaam | `skill_activated`; zonder `OTEL_LOG_TOOL_DETAILS=1` staat er `skill.name=custom_skill` (geredigeerd), met die variabele de echte naam | `codex.skill_invocation` gedocumenteerd, niet waargenomen (geen skill gebruikt) | niet getest |
| Branch of `vcs.*` | nee, ook niet met een origin-remote | nee | nee |
| Volume kleine sessie | ~10 spans, ~60 logregels | ~1200 spans, ~25 logregels, ~80 metricnamen | honderden interne spans |
| Persoonsgegevens | `user.email`, `user.account_uuid`, `user.account_id`, `organization.id` op elke regel; prompts `<REDACTED>` | `host.name`; prompts geredigeerd | `host.name` alleen als zelf gezet |

### Instellingsvolgorde in Claude Code

- `env` in `~/.claude/settings.json` wint van de omgeving van het proces. Run 1 met alleen procesvariabelen leverde niets op in de spike-collector: de gebruikersinstellingen zetten al `OTEL_EXPORTER_OTLP_ENDPOINT` naar een eigen backend en een eigen `OTEL_RESOURCE_ATTRIBUTES`.
- `--settings <bestand>` wint wel van de gebruikersinstellingen (run 2 en 3). Een sessie die lighthouse zelf start, kan zo endpoint en tags zetten.
- Gevolg: Claude Code stuurt naar één endpoint. Een gebruiker die al een eigen OTel-backend heeft, en lighthouse, moeten dat endpoint delen. De voor de hand liggende vorm is één lokale collector die naar beide doorstuurt (fan-out), of dat de bestaande collector van de gebruiker een kopie aan lighthouse geeft.
- `OTEL_RESOURCE_ATTRIBUTES` overschrijft, voegt niet samen. Lighthouse moet de bestaande waarde van de gebruiker overnemen en aanvullen.

### Koppeling voor interactieve sessies

- De `session_id` in de hook-payload (`SessionStart`, `PreToolUse`) is gelijk aan `session.id` op elke OTel-regel. De join werkt.
- De `PreToolUse`-hook op `Skill` krijgt `tool_input.skill` (`spike-review`) en `cwd`. Een hook kan dus op het moment zelf vastleggen: sessie, tijdstip, skill, branch (via `git -C <cwd> branch --show-current`).
- `skill_activated` in OTel heeft dezelfde informatie met tijdstempel en `prompt.id`, mits `OTEL_LOG_TOOL_DETAILS=1`.
- Daarmee wordt het ketenonderdeel een tijdvenster binnen een sessie: van `lighthouse-review-spec` tot de volgende ketenskill is `spec_review`. Dat werkt ook als het ketenonderdeel bij de start van de sessie nog niet bekend is.
- Het issue komt nog steeds uit de branch, maar per moment vastgelegd door de hook, niet achteraf geraden uit het transcript.

### Niet getest

- Codex-hooks en `codex.skill_invocation` in de praktijk.
- OpenCode met een werkend model (lokale versie 1.17.13; de free tier vraagt 1.18.0 of nieuwer).
- Gedrag als de collector niet draait: of Claude Code en Codex de sessie gewoon afmaken (verwacht ja) en hoeveel data dan verloren gaat (verwacht alles van die sessie).
- `vcs.*`-attributen bij een echte GitHub-remote (in run 3 stond een niet-bestaande `github.com/example/spike` als origin).
- Collector-processors om persoonsgegevens te strippen en Codex-spans te filteren.

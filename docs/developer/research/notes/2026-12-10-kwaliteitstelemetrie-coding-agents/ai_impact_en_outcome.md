# Outcome-level measurement of coding-agent quality (AI-impact tools, review bots, research) — as of 2026-12-09

Scope: who measures agent-output quality per PR/outcome after it lands in a repo, and how. LLM tracing platforms and OTel semconv excluded (covered elsewhere). Labels: **[OSI]** = OSI-approved open source; **[SaaS/proprietary]** = learn-from only.

## 1. Engineering-analytics / AI-impact tools: what they measure

### Takeaway
Commercial AI-impact tools measure AI *adoption share* (AI-assisted PR %, AI-line %), throughput, and generic DORA quality (change failure rate, rework) split by AI vs non-AI cohorts. Several now split by tool/agent and even model (Git AI, GitHub per-repo agent metrics), and GitHub added a review-comment "addressed rate" in Nov 2026. None found re-checks an issue's acceptance criteria after merge, and none attributes value to a chain step (spec review, plan review, lane).

### Cited Findings

**DX (getdx) — [SaaS/proprietary], now Atlassian**
- Atlassian agreed to buy DX for about $1B (announced 2025-09-18) — [TechCrunch](https://techcrunch.com/2025/09/18/atlassian-acquires-dx-a-developer-productivity-platform-for-1b); completion reported Oct 2025, DX joined the Atlassian Software Collection next to Jira, Bitbucket, Compass, Rovo Dev — [Nasdaq press release](https://www.nasdaq.com/press-release/atlassian-completes-acquisition-dx-advancing-engineering-intelligence-enterprises); [Atlassian blog](https://www.atlassian.com/blog/announcements/atlassian-acquires-dx)
- DX AI Measurement Framework has three dimensions: **Utilization** (daily/weekly active AI users, % of PRs AI-assisted), **Impact** (AI-driven time savings, DX Core 4 incl. change failure rate, developer satisfaction, change confidence, maintainability), **Cost** (AI spend total and per dev, net time gain = time saved minus AI spend, "agent hourly rate" = human-equivalent hours / AI spend) — [DX AI Measurement Framework](https://getdx.com/ai-measurement-framework/); [DX: how to implement](https://getdx.com/blog/how-to-implement-ai-measurement-framework/); [framework PDF](https://getdx.com/uploads/ai-measurement-framework.pdf)
- DX defines change failure rate as % of production changes causing degraded service, outages or rollbacks; it calls CFR the clearest signal of whether AI speed costs quality — [DX blog](https://getdx.com/blog/how-to-measure-ai-impact-engineering-team/)
- DX says perceptual measures (change confidence, perceived maintainability) cannot come from system data and need surveys — [DX blog](https://getdx.com/blog/measuring-engineering-productivity-in-the-ai-era/)

**Faros AI — [SaaS/proprietary]; Faros Community Edition status unclear**
- Faros classifies code as human-authored vs AI-generated with heuristics and models, and positions AI-generated code % and agent PRs as lower-tier diagnostics; primary KPIs are outcome metrics (cycle time, quality, delivery) — [Faros: lines of code is misleading](https://www.faros.ai/blog/lines-of-code-metric-ai-vanity-outcome); [Faros AI measurement and governance](https://www.faros.ai/blog/ai-measurement-and-governance)
- Faros reports "PRs merged without any human or agentic review is up 76.3%" (Faros research, own data) — [Faros: how AI affects developer productivity](https://www.faros.ai/blog/how-ai-affects-developer-productivity)
- Faros CE: `github.com/faros-ai/faros-community-edition` returns HTTP 404 on 2026-12-09 (checked via `gh api` and `curl -I`); not in the faros-ai org repo list. Forks survive under Apache-2.0, e.g. `UCSF-Developer-Experience/faros-community-edition` (last push 2026-12-05) — own check, `gh search repos "faros community edition"`. Inference: upstream CE was removed or made private; treat as not maintained upstream.

**Jellyfish, LinearB, Swarmia, Span — [SaaS/proprietary]** (sources mostly vendor or third-party analysis; verify)
- Span trained a proprietary detector (`span-detect-1`) that classifies AI-generated code at chunk level, tool-agnostic, to correlate AI code ratio with PR speed, review quality, defect rate — [rywalker.com analysis](https://rywalker.com/research/ai-engineering-intelligence); [Jellyfish list](https://jellyfish.co/library/best-ai-coding-analytics-platforms/)
- Jellyfish claims one dataset across adoption, token spend, delivery, quality and investment allocation; third-party analysis says its AI Impact view is less granular than code-attribution specialists — [Jellyfish](https://jellyfish.co/library/best-ai-coding-analytics-platforms/); [Sacra](https://sacra.com/chat/h/3d690886-e4a6-49e6-8e75-4fb7bcb094e2/)
- LinearB: "GenAI Code Impact" compares AI-assisted teams vs baseline delivery/quality trends; labeling-based attribution; sources conflict on whether a code-level AI/human split exists — [rywalker.com](https://rywalker.com/research/ai-engineering-intelligence)
- Swarmia: PR-level detection, no code-level split; time-based (low-confidence) AI-assisted attribution — [rywalker.com](https://rywalker.com/research/ai-engineering-intelligence)
- Datadog also ships an "AI impact" view in Delivery Performance with an "AI-assisted PRs" metric — [Datadog docs](https://docs.datadoghq.com/delivery_performance/ai_impact/)

**GitHub Copilot usage metrics API — [SaaS/proprietary], but the API is the most precise public definition set found**
- Feb 2026: enterprise-level PR throughput and time-to-merge, incl. PRs created by Copilot coding agent that merged — [GitHub changelog 2026-02-19](https://github.blog/changelog/2026-02-19-pull-request-throughput-and-time-to-merge-available-in-copilot-usage-metrics-api/); org-level parity 2026-02-25 — [changelog](https://github.blog/changelog/2026-02-25-org-level-metrics-api-now-includes-pull-request-throughput-metric-parity)
- Fields for agent-authored PRs: `pull_requests.total_merged_created_by_copilot`, `median_minutes_to_merge_copilot_authored` — [GitHub changelog 2026-04-08](https://github.blog/changelog/2026-04-08-copilot-reviewed-pull-request-merge-metrics-now-in-the-usage-metrics-api)
- Jul 2026: per-repository daily reports (`repos-1-day`) GA, covering Copilot coding agent and Copilot code review — [changelog 2026-07-17](https://github.blog/changelog/2026-07-17-repository-level-github-copilot-usage-metrics-generally-available/); May 2026: adoption cohorts — [changelog 2026-05-29](https://github.blog/changelog/2026-05-29-copilot-usage-metrics-api-adds-cohorts-for-ai-adoption/)
- **Nov 2026 "addressed rate" (closest public analogue to lighthouse Found/Adopted):** new `copilot_code_review` object per repo per day: `total_comments_evaluated`, `total_comments_addressed` (developer applied the suggestion, asked Copilot to fix, edited the code, or replied the fix comes in a later PR), `total_merged_no_human_change_request_after_review`, breakdowns `review_comments_by_severity` / `_by_review_tier` / `_by_comment_type` (bug, security, custom) / `_by_customization` (custom instructions, skills, MCP servers, none). Addressed rate = addressed / evaluated. Comments are evaluated **when the PR merges** and counted on merge day. Bot-opened PRs (e.g. Copilot cloud agent) are usually not evaluated. Contrast: `total_copilot_applied_suggestions` counts only applied ready-to-apply suggestions — [GitHub changelog 2026-11-05](https://blog.github.com/changelog/2026-11-05-usage-metrics-api-adds-code-review-details-and-addressed-rate/)
- A secondary source reports a user-level `pull_requests` object (Dec 2026); not confirmed in GitHub's changelog — [letsdatascience](https://letsdatascience.com/news/github-copilot-usage-metrics-api-adds-per-user-pull-request-b868b082)

**Claude Code analytics (Anthropic) — [SaaS/proprietary]**
- Dashboard at claude.ai/analytics/claude-code (Admins/Owners). Team/Enterprise: usage metrics, contribution metrics via GitHub app, leaderboard, CSV export — [Claude Code docs: analytics](https://code.claude.com/docs/en/analytics)
- Contribution metrics: merged PRs with at least one line written with Claude Code; lines in those PRs Claude Code helped write. Deliberately conservative: only high-confidence matches count; PR lines matched to session output "using multiple strategies". Separate "lines of code accepted" = accepted in session, excludes rejected, does **not** follow later deletions. github.com only; not for API/Console or Zero Data Retention orgs — [Claude Code docs](https://code.claude.com/docs/en/analytics)
- Contribution metrics public beta from 2026-01-29 — [Anthropic blog](https://claude.com/blog/contribution-metrics)

**Cursor team analytics**: not researched in depth (gap).

### Inferences
- The industry converged on: (a) attribution (which lines/PRs are AI), (b) cohort comparison of throughput and DORA quality (AI vs non-AI), (c) cost per developer. Unit of analysis is the developer/team/tool, not a pipeline step.
- GitHub's addressed rate is structurally the same as lighthouse "Adopted / Found" for review findings, with a sharper definition (enumerated actions, evaluated at merge). It is scoped to one reviewer (Copilot) and excludes bot-opened PRs, so it does not measure review *of agent output by another agent* in a chain.
- No vendor found measures "acceptance criteria re-checked after merge" (lighthouse Recovered). The nearest are CFR/rollback (production-level) and rework windows (code-level), neither tied to an issue's stated criteria.

### Gaps
- Cursor team analytics (AI-line share, Bugbot analytics) not verified.
- Whether Jellyfish/LinearB/Swarmia/Span compute revert or rework rate *per AI tool or model*: no primary doc found.
- Why Faros CE upstream disappeared: no announcement found.

## 2. Open-source options (attribution, DORA, AI plugins)

### Takeaway
OSS covers attribution (git-ai, Agent Trace spec) and generic DORA dashboards (Apache DevLake); git-ai already does per-PR agent/model attribution, rework within a week and cost per PR. None found ties outcomes to acceptance criteria or to chain steps.

### Cited Findings
- **Apache DevLake [OSI, Apache-2.0]**: active (last push 2026-12-08, repo `apache/devlake`) — own check `gh api repos/apache/incubator-devlake`. Microsoft DevBlog (2026-02-26) shows DevLake `gh-copilot` plugin collecting DAU, acceptance rates, seat use, correlated with DORA in Grafana — [Microsoft DevBlog](https://devblogs.microsoft.com/all-things-azure/measuring-actual-ai-impact-for-engineering-with-apache-devlake/); issue #8846: several Copilot Metrics Reports API fields not yet collected — [devlake mailing list](https://mail-archive.com/dev@devlake.apache.org/msg07589.html)
- DevLake PR #8808 adds a Claude Code integration (Anthropic analytics collectors, Grafana dashboards); mirrors disagree on merged (2026-05-30) vs open — [mirror](https://gh.r-mj.com/apache/devlake/pull/8808)
- **Four Keys [OSI, Apache-2.0]**: `dora-team/fourkeys` is archived, last push 2024-01-23 — own check via `gh api`. Not an option.
- **git-ai [OSI, Apache-2.0]** (`git-ai-project/git-ai`, ~3k stars, last push 2026-12-09) — own check via `gh api`. Installs hooks into agents, checkpoints in `.git/ai/`, writes an authorship log as git note under `refs/notes/ai` marking AI-written lines — [con/serve docs](https://con.github.io/serve/tools/ai-sessions/git-ai)
- git-ai DevLake plugin table `_tool_gitai_pull_requests` (one row per PR): `ai_aided`, `percent_ai`, `ai_lines`, `human_lines`, `unknown_lines`, `primary_agent`, `primary_model`, token fields, `estimated_cost_usd`, `cost_completeness`; self-hosted Git AI via `GITAI_ENDPOINT` — [Git AI docs](https://usegitai.com/docs/sdk-api/devlake-plugin)
- Git AI teams product (self-hosted or cloud; license of teams part not stated): "% AI merged to production", "AI-Code Rework" (% reworked within a week of shipping), churned/reworked lines, cost per PR, generated-to-shipped line ratio, incidents tied to AI sessions, autonomy (human turns, tool calls); Agent and Model columns per PR — [usegitai.com](https://usegitai.com/)
- **Agent Trace spec** (Cursor RFC v0.1.0, Jan 2026, CC BY 4.0): trace record = `version`, `id`, `timestamp`, `files`; optional `vcs`, `tool`, `metadata`; contributor `human|ai|mixed|unknown`; `model_id` in models.dev `provider/model` format; conversation `url`, `related`; ranges `start_line`/`end_line`, optional `content_hash`. Storage left open (files, git notes, DB). Explicit non-goal: "We don't evaluate whether AI contributions are good or bad"; outcome data only via vendor `metadata` keys — [agent-trace.dev](https://agent-trace.dev/)
- Backed by Cognition (Devin), Cloudflare, Vercel, git-ai and others (2026-01-29) — [Cognition blog](https://cognition.ai/blog/agent-trace); Thoughtworks Radar: "Assess" — [Thoughtworks Radar](https://www.thoughtworks.com/radar/platforms/agent-trace); [InfoQ](https://www.infoq.com/news/2026/02/agent-trace-cursor)
- Conflict: agent-trace.dev points to `github.com/cursor/agent-trace`, but that URL returned HTTP 404 on 2026-12-09 (own `curl -I` and `gh api`). Repo may have moved or gone private.

### Inferences
- An outcome record for lighthouse could reuse Agent Trace as the attribution layer (CC BY 4.0 spec; `model_id`, `tool`, conversation URL) and put chain-part data (step, lane, review round, Found/Adopted/Recovered) under a reverse-domain `metadata` key. That keeps it on an open standard and fills the spec's stated non-goal.
- git-ai `primary_agent`/`primary_model` + rework-within-a-week is the closest OSS precedent for per-model outcome quality. It has no notion of spec/plan/review steps.

### Gaps
- git-ai teams/cloud license not stated; only the CLI is confirmed Apache-2.0.
- Exact definition of git-ai "rework" (window, line matching) not found in primary docs.

## 3. AI code review tools measuring their own value (Found/Adopted analogue)

### Takeaway
Review vendors converged on "resolved/addressed by merge time", judged at merge, often by an LLM judge. Cursor and GitHub publish definitions; most figures are vendor-run and not comparable across vendors.

### Cited Findings
- **Cursor Bugbot [SaaS/proprietary]**: "resolution rate" = share of flagged bugs the author resolved in the final code, determined by AI **at PR merge time**; Cursor spot-checked every example with the PR author during development and says the LLM classified nearly all correctly — [Cursor: building Bugbot](https://cursor.com/blog/building-bugbot)
- Bugbot resolution: 52% at out-of-beta (Jul 2025) — [Cursor](https://cursor.com/en/blog/bugbot-out-of-beta); 76% in a later post — [Cursor: Bugbot learning](https://cursor.com/blog/bugbot-learning); about 80% at default effort by May 2026 — [Cursor guide](https://cursor.com/guides/ai-code-review)
- Cursor cross-vendor comparison on public repos with an LLM judge checking each AI review comment for "addressed by merge": Bugbot 78.13%, Greptile 63.49%, CodeRabbit 48.96% (Cursor's own analysis) — [Cursor: building Bugbot](https://cursor.com/blog/building-bugbot)
- Greptile: 43% of comments addressed (up from 30% in v3), per a third-party review — [baeseokjae review](https://baeseokjae.github.io/posts/greptile-review-2026/) (secondary, unverified against Greptile)
- Generic guide metric: bot comment resolution rate = addressed vs dismissed, target >60% — [codepulsehq](https://codepulsehq.com/guides/ai-code-review-bots-2026) (secondary)
- Catch-rate benchmarks (seeded bugs) are a different metric from acceptance: Macroscope 48.3%, CodeRabbit 45.8%, Bugbot 42.4% on 118 bugs (vendor-run); Greptile 82% in its own benchmark vs 24% in Macroscope's — [Macroscope benchmark](https://macroscope.com/blog/code-review-benchmark)
- GitHub Copilot code review addressed rate (see section 1): enumerated actions incl. "reply that fix comes in a later PR" count as addressed — [GitHub changelog](https://blog.github.com/changelog/2026-11-05-usage-metrics-api-adds-code-review-details-and-addressed-rate/)

### Inferences
- Common definition: Adopted = finding addressed at merge time, judged by LLM against final diff, validated by spot-check with authors. Lighthouse can copy: (1) evaluate at merge, (2) enumerated action list, (3) LLM judge with a reported agreement check (kappa), (4) breakdown by severity and comment type.
- A high addressed rate can also mean noise was low, not that value was high. Precision (addressed/found) and recall (catch rate on seeded bugs) are different axes; vendors mix them.
- None links a review finding to what happened after merge (whether an un-adopted finding later became a bug). That is a lighthouse opening.

### Gaps
- CodeRabbit, Graphite (Diamond), Qodo: no primary published definition of acceptance/resolution rate found. A claim "developers accepted 36.4% of 31,073 CodeRabbit comments" (arXiv study via blog) could not be verified.

## 4. Research on post-merge quality of agent PRs

### Takeaway
2026 research moved from "is the agent PR merged?" to "what happens after merge": follow-up fixes, reverts, churn, survival, security. Results are agent-specific and highly sensitive to measurement choices. Agent and model are the attribution unit; no study attributes outcomes to pipeline steps or checks acceptance criteria.

### Cited Findings
- **AIDev dataset**: 932,791 agentic PRs by five agents (Codex, Copilot, Devin, Cursor, Claude Code) across 116,211 repos, 72,189 devs, cutoff 2025-08-01; curated AIDev-pop 33,596 PRs from 2,807 repos with >100 stars — [AIDev paper arXiv 2602.09185](https://arxiv.org/html/2602.09185v1); first release had 456,535 PRs — [arXiv 2507.15003](https://arxiv.org/html/2507.15003v1)
- Acceptance by task type: docs/CI/build PRs merge more; performance and bug-fix PRs merge least — [arXiv 2601.15195](https://arxiv.org/html/2601.15195v1). Task-level acceptance: Codex 0.83, Cursor 0.67, Claude 0.66, Copilot 0.45 — [arXiv 2602.02345](https://arxiv.org/html/2602.02345v1)
- **Follow-up fixes (closest to lighthouse Recovered)**: Takerngsaksiri, Duong, Barnett (arXiv 2609.26847, Sep 2026): 6,774 merged agent PRs (AIDev-pop, >=500 stars) vs 5,044 human PRs; merges linked to candidate fixes, each verified by human annotators and an LLM judge (kappa 0.78 vs 0.77 human-human). Merged agent PRs attract verified fixes at **1.62x the odds** of human PRs; 69.6% of fixes for agent merges come from the same agent; 76.4% of verified fix PRs are agent-authored — [arXiv 2609.26847](https://arxiv.org/abs/2609.26847)
- **Five-agent post-merge study**: Kraishan (arXiv 2609.17598, Sep 2026): 37,623 provenance-labeled PRs, 2,807 repos, 90-day maintenance window; reverts Codex 6.1% vs human 11.5% (OR 0.50), Devin 14.5% (OR 1.31); pooled agent code less likely to contain a security smell (OR 0.63); Copilot drew most human reviews/change requests; Claude Code longest wait to first human review (median 12.6 h); "quality differences are vendor-specific" — [arXiv 2609.17598](https://arxiv.org/abs/2609.17598); Claude Code reported lowest churn per changed line after size normalization (search snippet, not verified in abstract) — [PDF](https://arxiv.org/pdf/2609.17598)
- **Post-merge fate**: Xia and Miller (arXiv 2607.09902, Jul 2026), 182 repos: overall maintenance rates similar for agent vs human, but agentic contributions need significantly more corrective maintenance and introduce more security weaknesses and dependency vulnerabilities; each +10pp in a project's no-review rate associates with ~6% more agentic maintenance burden — [arXiv 2607.09902](https://arxiv.org/abs/2607.09902)
- **Survival**: 2,802 merged PRs (1,470 agent, 1,332 human), 215 repos: agent-attributed code not modified sooner than human code — [arXiv 2601.16809](https://arxiv.org/pdf/2601.16809)
- **Measurement sensitivity**: Rahman, Begoug, Shihab (arXiv 2611.21784, Nov 2026): 854,139 lines, 88 survival specifications; treating lines as independent vs clustering by repository flips the verdict (15 of 22 vs 3 of 22 specs say agent code modified sooner); within repositories no specification detects a difference; LLM intent classifiers kappa 0.69-0.72 vs keyword rules 0.38; five published designs each flip with one choice — [arXiv 2611.21784](https://arxiv.org/abs/2611.21784)
- Bug-fix PRs: raw issue-count differences across agents largely disappear after normalizing by churn (1,210 merged bug-fix PRs) — [arXiv 2601.20109](https://arxiv.org/abs/2601.20109)
- **DORA 2025** (State of AI-assisted Software Development): 90% use AI at work; AI adoption now linked to higher throughput (reversal from 2024) but still to more instability; AI "amplifies" strengths and dysfunctions; introduces the DORA AI Capabilities Model (seven capabilities) — [Google blog](https://blog.google/technology/developers/dora-report-2025/); [report PDF](https://services.google.com/fh/files/misc/2025_state_of_ai_assisted_software_development.pdf); [TechTarget](https://www.techtarget.com/searchsoftwarequality/news/366631712/Google-DORA-Software-delivery-caught-up-to-AI-coding-tools). DORA 2024: +25% AI adoption associated with -7.2% delivery stability (secondary citation) — [The New Stack](https://thenewstack.io/how-to-measure-the-roi-of-ai-coding-assistants/). Note: DORA 2025 is a 2025 claim; no 2026 DORA report checked.

### Inferences
- Research has validated methods lighthouse can borrow for Recovered: link merge to later fix commits/PRs, verify with LLM judge plus human sample, report kappa; normalize by churn/size; cluster by repository; fixed windows (7 days, 90 days).
- Finding that the same agent fixes 69.6% of its own merged defects means "recovered" work is mostly invisible as agent cost unless the follow-up is linked to the original issue. Lighthouse's reopen/fix link is exactly that linkage.
- The no-review-rate finding (2607.09902) supports measuring review steps separately: review presence lowers downstream maintenance burden.

### Gaps
- METR studies (e.g. 2025 RCT on developer speed) and SWE-bench variants measuring regressions: not researched within budget.
- Per-agent follow-up-fix numbers in 2609.26847 only in full paper; not read.
- Full DORA 2025 instability metrics not read from primary PDF.

## 5. Concepts worth copying

### Takeaway
Copyable definitions exist for attribution, addressed rate, rework window, follow-up-fix linkage and survival. Acceptance-criteria re-verification after merge and per-chain-step value appear in no tool or study found: lighthouse's Recovered and per-step Found/Adopted remain distinctive as of 2026-12-09.

### Cited Findings
- Addressed rate = addressed/evaluated, evaluated at merge, enumerated actions — [GitHub changelog](https://blog.github.com/changelog/2026-11-05-usage-metrics-api-adds-code-review-details-and-addressed-rate/)
- Resolution rate by LLM judge at merge, spot-checked with authors — [Cursor](https://cursor.com/blog/building-bugbot)
- Rework = % of AI lines reworked within one week of shipping; generated-to-shipped ratio — [Git AI](https://usegitai.com/)
- Conservative attribution (count only high-confidence matches; accepted lines do not track later deletion) — [Claude Code docs](https://code.claude.com/docs/en/analytics)
- Line-range attribution record with `model_id`, `tool`, conversation URL, `metadata` extension — [Agent Trace](https://agent-trace.dev/)
- Verified follow-up fix linkage with odds ratios vs same-repo human baseline — [arXiv 2609.26847](https://arxiv.org/abs/2609.26847)
- Measurement-robustness: cluster by repository, report several windows — [arXiv 2611.21784](https://arxiv.org/abs/2611.21784)
- Net time gain and agent hourly rate as cost-side metrics — [DX](https://getdx.com/ai-measurement-framework/)

### Inferences
- Candidate lighthouse definitions: Adopted rate per step = addressed/evaluated with GitHub's action list; Recovered = verified follow-up fix or failed AC re-check linked to the issue within N days, LLM judge with reported kappa; normalize by changed lines; compare against same-repo human/no-step baseline.
- Moat claim holds for "per chain part" and "AC re-check after merge"; it does not hold for per-model attribution, rework rates or review addressed rates, which GitHub, Cursor, Git AI and research already do.

### Gaps
- No source found that measures value of spec review or plan review (pre-code steps) at all. Absence of evidence, not proof of absence; vendor roadmaps not checked.

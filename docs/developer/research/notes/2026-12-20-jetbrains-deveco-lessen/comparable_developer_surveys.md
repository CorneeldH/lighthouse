# Comparable 2026 developer surveys on AI coding assistants and agents (vs JetBrains State of Developer Ecosystem 2026)

Research date: 2026-12-20. Language of notes: English (input for a Dutch report writer). Numbers quoted as the source gives them. "Vendor" marks a survey run or paid for by a company that sells AI/dev tooling. Every source here has a commercial interest (Stack Overflow sells Stack Internal/AI data; GitHub sells Copilot; Sonar sells code verification; GitLab sells Duo/governance; Atlassian sells Rovo/DX; Docker sells agent tooling; LeadDev sells events/media). JetBrains itself sells IDEs and Junie/AI Assistant.

## 1. Stack Overflow Developer Survey 2026 (and April 2026 agent pulse; 2025 for trend)

### Takeaway
Stack Overflow 2026 (30,000+ respondents, 169 countries, published 2026-10-06) confirms that AI coding tools are the norm (66% of AI users use coding assistants/agents; 73% of them daily; 17.2% use no AI tools) and that agents went mainstream in 2026 (pulse: agent use 31% → 59%, daily use at work 14% → 37%). It nuances JetBrains on trust and autonomy: trust is conditional on easy verification (48%), only 6.6% trust AI with important decisions, 63% rarely/never let agents run on autopilot, and debugging is something developers DO use AI for (61–64%), which partly contradicts "developers avoid delegating debugging".

### Cited Findings
**Sample / method (2026 main survey)**
- More than 30,000 respondents; fieldwork of "seven weeks"; results published 2026-10-06; AI-sourcing chart based on 16,664 respondents — [Stack Overflow blog, 2026 results](https://stackoverflow.blog/2026/10/06/the-results-of-the-2026-developer-survey-are-here/)
- "More than 30,000 responses from technologists in 169 countries"; fieldwork dates not stated — [IT Brief UK](https://itbrief.co.uk/story/stack-overflow-survey-shows-developers-trust-ai-with-caveats)
- Survey opened 2026-06-23 "for human developers only" — [Stack Overflow blog](https://stackoverflow.blog/2026/06/23/the-2026-developer-survey-is-now-open-for-human-developers-only/) (title only seen in search results; not fetched)

**AI tool use**
- Coding assistants or coding agents used by 66%; general-purpose chat tools 63%; automated agent workflows 26.2%; did not use AI tools 17.2% — [IT Brief UK](https://itbrief.co.uk/story/stack-overflow-survey-shows-developers-trust-ai-with-caveats); 66%/63% also on [survey.stackoverflow.co/2026/ai](https://survey.stackoverflow.co/2026/ai)
- 73% of people who use coding assistants or agents use them daily — [Stack Overflow blog, 2026 results](https://stackoverflow.blog/2026/10/06/the-results-of-the-2026-developer-survey-are-here/)
- Daily AI users (n = 10,926): 4+ hours/day 31%; 2–4 h 24.1%; 1–2 h 25.3%; <1 h every day 12.2%; <1 h not every day 7.0% — [SO 2026 AI page](https://survey.stackoverflow.co/2026/ai)
- Coding agents used: Claude Code 66%, GitHub Copilot 59% (note: a second, unrelated "66%") — [SO 2026 AI page](https://survey.stackoverflow.co/2026/ai)
- 70% ask an AI agent when looking for answers; 83% search online — [Stack Overflow blog, 2026 results](https://stackoverflow.blog/2026/10/06/the-results-of-the-2026-developer-survey-are-here/)

**Favourability**
- 62% of all respondents view AI at least somewhat positively; 71% among daily users — [Stack Overflow blog, 2026 results](https://stackoverflow.blog/2026/10/06/the-results-of-the-2026-developer-survey-are-here/)
- Favourable views outnumber unfavourable "almost 3 to 1" — [SO 2026 AI page](https://survey.stackoverflow.co/2026/ai)

**Trust**
- 48% trust AI when answers are easy to validate; 16% extend trust to most non-critical tasks — [SO 2026 AI page](https://survey.stackoverflow.co/2026/ai)
- 6.6% would trust AI with an important decision — [IT Brief UK](https://itbrief.co.uk/story/stack-overflow-survey-shows-developers-trust-ai-with-caveats)
- 93% say source attribution is needed to trust AI output — [Stack Overflow blog, 2026 results](https://stackoverflow.blog/2026/10/06/the-results-of-the-2026-developer-survey-are-here/); contradicted/differently framed by "78.7% important or very important" — [IT Brief UK](https://itbrief.co.uk/story/stack-overflow-survey-shows-developers-trust-ai-with-caveats)
- Most trusted context sources for AI: project goals and requirements (85%), code and docs (73%) — [Stack Overflow blog, 2026 results](https://stackoverflow.blog/2026/10/06/the-results-of-the-2026-developer-survey-are-here/)

**Tasks**
- Top tasks AI is used for (n = 12,547): generating code in a familiar area 69.3%; debugging, troubleshooting or refactoring 63.8%; straightforward technical questions 59.4%; writing or improving tests 58.1%; generating code in an unfamiliar area 56.0% — [SO 2026 AI page](https://survey.stackoverflow.co/2026/ai)
- Blog gives rounded/different figures: familiar code 67%, debugging 61%, deploying/operating/troubleshooting production systems 20% — [Stack Overflow blog, 2026 results](https://stackoverflow.blog/2026/10/06/the-results-of-the-2026-developer-survey-are-here/)
- 66% found AI useful for debugging or refactoring; 74% for implementation — [IT Brief UK](https://itbrief.co.uk/story/stack-overflow-survey-shows-developers-trust-ai-with-caveats)
- Usefulness: implementation and debugging rated useful/very useful by over 70%; communication 35%; design 49% — [SO 2026 AI page](https://survey.stackoverflow.co/2026/ai)

**Reasons to avoid AI (n = 13,857)**
- Does not avoid AI 41.3%; losing job skills 17.1%; moral/ethical 15.2%; privacy or security 13.0%; environmental 8.2%; lack of training 2.6% — [SO 2026 AI page](https://survey.stackoverflow.co/2026/ai)

**Governance and cost**
- 24% say employer published approved AI tools or formal guidance; three in ten say AI use at work is optional and left to the individual — [IT Brief UK](https://itbrief.co.uk/story/stack-overflow-survey-shows-developers-trust-ai-with-caveats)
- Organizational cost controls: 38% set usage limits, 28% reviewed spending data, 27% use different models for different work, 25% limit who can use AI; 21% say org is spending more on AI; prompt/model choice priorities quality 75% vs cost 38% — [Stack Overflow blog, 2026 results](https://stackoverflow.blog/2026/10/06/the-results-of-the-2026-developer-survey-are-here/)

**April 2026 agent pulse survey (separate sample)**
- 1,100 developers and working professionals, late April 2026 — [SO blog, "Agents on a leash"](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)
- Agent use (any frequency) 31% (2025 survey) → 59% (April 2026); daily at work 14% → 37%; weekly 9% → 13%; monthly or less 8% → 9% — [same](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)
- Daily agent use by role: architects 52%, senior executives 50%, full-stack developers 40%; by industry: fintech 55%, software development 44%, government 35%, higher education 26%, energy 17% — [same](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)
- 63% rarely or never let agents run entirely on autopilot; 60% block agents from making unapproved system changes — [same](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)
- 68% prefer predictable single-agent setups; workflows: 69% single agent, 17% multiple specialized agents, 16% multiple coordinated agents — [same](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)
- Barriers: accuracy top concern ("strongly agree" fell 57% → 47%); security second (56% → 44%); cost as barrier 53% (2025) → 38% — [same](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)
- Coding assistants past six months: GitHub Copilot 61%, Claude Code 51%, OpenAI Codex 20%, Cursor 20% (charts give different numbers, e.g. Copilot 41% "past year" — internal inconsistency in the article) — [same](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)
- No mention of agent guideline/instruction files (AGENTS.md etc.) in the pulse article — [same](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)

**2025 baseline (trend only)**
- 49,000+ respondents; 80% use AI tools in their workflows; trust in AI accuracy fell from 40% to 29%; positive favourability fell from 72% to 60%; 45% name "AI solutions that are almost right, but not quite" as top frustration; 66% spend more time fixing almost-right code; 75% would ask a person when they don't trust AI; 52% say agents affected how they work; ~72% say vibe coding is not part of professional work — [SO blog 2025 results](https://stackoverflow.blog/2025/12/29/developers-remain-willing-but-reluctant-to-use-ai-the-2025-developer-survey-results-are-here/)
- Press summaries of the same 2025 survey: 84% use or plan to use AI; 46% distrust accuracy vs 33% trust; 3% highly trust; 66% "almost right" as biggest frustration; ~45% debugging AI code more time-consuming — [The Register](https://www.theregister.com/2025/07/29/coders_are_using_ai_tools/), [VentureBeat](https://venturebeat.com/technology/stack-overflow-data-reveals-the-hidden-productivity-tax-of-almost-right-ai-code). CONFLICT: the 45%/66% labels are swapped between the SO blog summary and press coverage; the "29% trust" (blog) vs "33% trust / 46% distrust" (press) are different cuts. Writer should cite one source consistently.

### Inferences
- Confirms JetBrains "AI is the norm" and "agents mainstream" (SO pulse 59% any agent use; 37% daily at work). JetBrains' "more than half use agents in >60% of tasks" is a stronger intensity claim; SO measures hours/day (31% of daily users 4+ h) rather than share of tasks, so not directly comparable.
- Nuances JetBrains on debugging: SO shows debugging/refactoring is the #2 AI use case (61–64%). Reconcilable: JetBrains is about *delegating to agents*; SO is about *using AI as help*. SO's low figure for production ops (20%) does match "avoid delegating risky work".
- Supports JetBrains' "specs and verification": SO trust is conditional on easy validation (48%); project goals/requirements are the most trusted context (85%) — this is close to "give agents specs".
- Supports JetBrains on governance gap: only 24% have official tooling/policy; 30% optional.
- Security/privacy: SO pulse puts security as #2 barrier (44% strongly agree), behind accuracy — a nuance to JetBrains' "half of companies name privacy/security top concern" (SO asks individuals, JetBrains asks companies).

### Gaps
- No SO 2026 figure for "almost right" frustration, code-review delegation or code ownership found on the fetched pages; the full data download may contain it.
- Fieldwork dates for the 2026 main survey not stated beyond "seven weeks" (survey opened 2026-06-23 per blog title).
- The Register's 2026 article was behind a paywall/bot block (tollbit) and not read.

## 2. GitHub Octoverse 2026 (platform telemetry, not a survey)

### Takeaway
Octoverse 2026 (Oct 1 2025 – Sep 30 2026, published 2026-10-28) is telemetry from 225M+ developers. It confirms massive agent uptake (>40% of September 2026 PRs started from an agent draft, up from 17% in March) and is the only source here that links agent configuration files to activity (new repos with an agent configuration file logged 8x as many commits) — indirect support for JetBrains' "guideline files are the most common practice".

### Cited Findings
- Period Oct 1 2025 – Sep 30 2026; public + private repos for most metrics; excludes spam, staff and identifiable bots — [GitHub blog Octoverse 2026](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)
- More than 40% of PRs in September 2026 started with an agent's first draft, up from 17% in March; 110 million in September, ~6x March — [same](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)
- Among repos created this year, those with an agent configuration file logged eight times as many commits as new repos without one (AGENTS.md not named explicitly) — [same](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)
- Agent-involved PRs merged within two weeks: 83% (February) → 90% (September); comparison group ~86% — [same](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)
- Agent-started PRs change multiple files ~87% vs 79% without agent — [same](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)
- 55% of Copilot monthly active users use agentic features (35% a year earlier); Copilot cloud agent +230% YoY vs agent chat +85% — [same](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)
- AI-assisted code review and GitHub Advanced Security usage each grew >90% YoY; push protection 5.8 billion scans; 30M+ Dependabot PRs merged — [same](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)
- Multi-model: 61% of Copilot users who selected a model used more than one (50% four months earlier); 47 distinct models in September; no model >25% of requests; requests split 38 general / 37 deep reasoning / 25 fast — [same](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)
- Languages: TypeScript #1, Python #2, JavaScript #3 by contributors (+3.62M, +3.23M, +1.82M monthly contributors); Rust fastest-growing (doubled); TypeScript primary language in 35% of new repos with agent signal vs 24% without; Go only in a forecast chart — [same](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)
- 17.9 billion pushes; 225M+ developers — [same](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)
- 2024/2025 figures were recalculated with a new method; only agent involvement GitHub can detect is counted — [Visual Studio Magazine](https://visualstudiomagazine.com/articles/2026/10/29/github-octoverse-agents-started-more-than-40-percent-of-september-pull-requests.aspx) (from search summary; not fetched)

### Inferences
- Octoverse supports JetBrains' agent-adoption and guideline-file claims with behavioural data, but the 8x commit correlation is not causal (repos with config files are likely more active projects).
- Rising merge rates of agent PRs (90%) sit uneasily next to JetBrains' "shift to reviewing/correcting": either review got better/faster or agent PRs are smaller/better scoped. Octoverse does not measure review effort.
- Relevant for a Go-based tool: Go has no headline growth figure; TypeScript dominates agent-era new repos.

### Gaps
- No survey data on developer sentiment, ownership or trust in Octoverse 2026.
- Exact share of PRs from the Copilot coding agent vs third-party agents (Claude Code, Codex) not found.

## 3. Sonar State of Code Developer Survey (2026 edition, Jan 2026; "2027" edition, Nov 2026) — vendor: code verification

### Takeaway
Sonar is the strongest external confirmation of JetBrains' "work shifts to reviewing/correcting AI output": in the Nov 2026 edition 53% spend more time reviewing than creating code (18% before AI), 76% generate code faster than they can verify, 94% don't fully trust AI code. Strong vendor bias: Sonar sells verification.

### Cited Findings
**2026 edition (published 2026-01-08; "over 1,100 developers globally"; fieldwork not stated)**
- AI accounts for 42% of committed code; expected 65% by 2027 — [Sonar press release Jan 2026](https://www.sonarsource.com/company/press-releases/sonar-data-reveals-critical-verification-gap-in-ai-coding/)
- 72% of developers who tried AI use it every day; average team uses four AI coding tools; 64% have started using autonomous AI agents — [same](https://www.sonarsource.com/company/press-releases/sonar-data-reveals-critical-verification-gap-in-ai-coding/)
- 96% don't fully trust AI code is functionally correct; only 48% always check AI-assisted code before committing — [same](https://www.sonarsource.com/company/press-releases/sonar-data-reveals-critical-verification-gap-in-ai-coding/)
- 38% say reviewing AI code takes more effort than reviewing human code (juniors more so) — [same](https://www.sonarsource.com/company/press-releases/sonar-data-reveals-critical-verification-gap-in-ai-coding/)
- Toil holds at 24% of the work week regardless of AI use frequency — [same](https://www.sonarsource.com/company/press-releases/sonar-data-reveals-critical-verification-gap-in-ai-coding/)
- 35% access AI tools through personal accounts rather than work-sanctioned ones (shadow AI) — [same](https://www.sonarsource.com/company/press-releases/sonar-data-reveals-critical-verification-gap-in-ai-coding/)
- Negative effects on tech debt: code that looks correct but isn't reliable (53%), unnecessary/duplicative code (40%) — [same](https://www.sonarsource.com/company/press-releases/sonar-data-reveals-critical-verification-gap-in-ai-coding/)
- Press noted vendor bias — [The Register](https://www.theregister.com/2026/01/09/devs_ai_code/) (search summary)

**"2027" edition (press release 2026-11-12; 1,026 developers and engineering managers; fieldwork not stated)**
- AI generates or significantly assists an average 65% of committed code — [Sonar press release Nov 2026](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)
- 94% don't fully trust AI code; 39% completely agree AI code is always checked before commit; 76% generate AI code faster than they can verify; 77% say strong verification tools increase trust — [same](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)
- 53% spend more time reviewing code than creating it, up from 18% before adopting AI — [same](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)
- Toil sources: unclear requirements 37%; correcting or rewriting AI code 26% — [same](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)
- 42% very/extremely concerned well-written AI code makes bugs harder to spot; only 23% have AI-specific guidelines or automated checks — [same](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)
- 76% use AI coding tools for business- or mission-critical services — [same](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)
- 34% expect agentic "software factories" within a year (5% today) — [same](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)
- 36% say their team measures AI productivity impact and can see results; 22% unsure what ROI AI delivered — [same](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)

### Inferences
- Confirms JetBrains on verification and review shift, and on measurement gaps (Sonar 36% measure & see results ≈ JetBrains' 38% of managers not tracking, from the other side).
- "Unclear requirements" as top toil (37%) supports JetBrains' point that experienced developers give agents specs.
- Only 23% with AI-specific guidelines/checks — contrasts with JetBrains' guideline files being the "most common" practice: guideline files for agents (prompt-side) are not the same as org-level verification rules (output-side).

### Gaps
- No Sonar methodology (fieldwork, panel provider, weighting) on the press pages; full PDF not read.

## 4. GitLab — Global DevSecOps Report (Nov 2025) and AI Accountability Report (June 2026) — vendor

### Takeaway
GitLab/Harris Poll (June 2026, n = 1,528, six countries) strongly confirms JetBrains on governance/integration: 80% adopted AI tools faster than governance, 92% report governance challenges, 85% say the bottleneck moved from writing to reviewing/validating, only 28% have fully integrated SDLC tools.

### Cited Findings
- AI Accountability Report: 1,528 developers and technology buyers across six countries; conducted by The Harris Poll; released 2026-06-23; fieldwork not stated — [GitLab press release](https://about.gitlab.com/press/releases/2026-06-23-gitlab-research-reveals-organizations-are-generating-ai-code-faster-than-they-can-control-it/)
- 91% of orgs use 2+ AI coding tools, 54% use 3+; 60% say ROI exceeded expectations; 78% faster code output; 79% individual productivity gains but delivery not sped up equally ("AI Paradox") — [same](https://about.gitlab.com/press/releases/2026-06-23-gitlab-research-reveals-organizations-are-generating-ai-code-faster-than-they-can-control-it/)
- 85% agree AI shifted the bottleneck from writing code to reviewing and validating it — [same](https://about.gitlab.com/press/releases/2026-06-23-gitlab-research-reveals-organizations-are-generating-ai-code-faster-than-they-can-control-it/)
- 73% say code quality improved; 73% concerned about maintainability; 82% say AI code is a new tech-debt risk they are not prepared for — [same](https://about.gitlab.com/press/releases/2026-06-23-gitlab-research-reveals-organizations-are-generating-ai-code-faster-than-they-can-control-it/)
- 43% cannot reliably distinguish AI-generated from human code; 87% confident they could attribute an incident within 24 h, but 34% of those with an incident could not — [same](https://about.gitlab.com/press/releases/2026-06-23-gitlab-research-reveals-organizations-are-generating-ai-code-faster-than-they-can-control-it/)
- Only 28% have fully integrated SDLC tools; barriers: structural differences 43%, fragmented toolchains 40%, no code-origin tracking 39% — [same](https://about.gitlab.com/press/releases/2026-06-23-gitlab-research-reveals-organizations-are-generating-ai-code-faster-than-they-can-control-it/)
- 92% report governance challenges; 80% adopted AI faster than governance policies; 84% say biggest challenge is governing AI code after creation; 91% likely to invest in AI code governance tools within 12 months — [same](https://about.gitlab.com/press/releases/2026-06-23-gitlab-research-reveals-organizations-are-generating-ai-code-faster-than-they-can-control-it/)
- Only 21% report productivity gains beyond code generation itself — [The New Stack](https://thenewstack.io/agentic-infrastructure-ai-governance/) (from search summary; not fetched)
- Global DevSecOps Report ("2026" edition, released 2025-11-10): Harris Poll, 3,266 DevSecOps professionals; 7 hours/week lost to inefficient processes; "managing AI agents instead of coding" among top expected role changes — [GitLab press release Nov 2025](https://about.gitlab.com/press/releases/2025-11-10-gitlab-survey-reveals-the-ai-paradox/) (search summary; not fetched)

### Inferences
- 43% unable to distinguish AI from human code relates to JetBrains' 46% "less code ownership": provenance and ownership erode together.
- Strong vendor bias: GitLab sells exactly the governance/integrated platform the report recommends (91% intend to buy).

### Gaps
- No agent-specific statistics on the press page; full report not read.

## 5. Atlassian State of Developer Experience 2026 — vendor

### Takeaway
Atlassian (n = 1,560: 1,155 ICs + 405 leaders; self-reported; reported 2026-10-27) contradicts the optimistic time-saving narrative: developers reporting 10+ h/week saved fell from 68% (2025) to 26%; 65% spend time correcting AI output that missed intent; 49% spend 4+ h/week managing AI. Confirms JetBrains' review/correct shift and measurement weakness (only 42% of leaders have right metrics; 60% say AI use itself is treated as a productivity signal).

### Cited Findings
- Sample 1,560 (1,155 individual contributors, 405 engineering leaders); surveyed "during 2026"; self-reported, "not system-level telemetry"; 2025 edition ~3,500 respondents in six countries — [InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026)
- 10+ hours saved weekly: 68% → 26% (ITPro reports 25%) — [InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026); [ITPro](https://www.itpro.com/software/development/speeding-up-coding-alone-wont-translate-into-business-outcomes-developers-are-shipping-software-at-record-pace-with-ai-but-time-savings-are-being-squandered)
- 95% of developers and 96% of leaders say org actively uses AI in engineering; 87% say AI helps ship faster; 80% deliver more without longer hours — [InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026)
- 49% of developers spend 4+ h/week managing AI tools (leaders 57%); 65% spend time correcting AI output that missed intent (leaders 72%); 29% name reviewing/managing AI code as friction — [InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026)
- Only 28% report noticeably less friction; top friction: finding information 51%, meetings 50%, context switching 45%, tech debt 44% — [InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026)
- 60% say AI use is treated as a productivity signal; 41% sometimes use AI more than necessary because expected to; only 42% of leaders have the right metrics to separate real gains from activity — [InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026)
- 17% of developers / 23% of leaders report a clear, actively implemented AI strategy; with such a strategy 41% report less friction vs 22% (not causal) — [InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026)
- Developers saying leadership doesn't understand their challenges: 44% (2024), 63% (2025), 66% (2026) — [InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026)

### Inferences
- "AI usage as a productivity signal" (60%) parallels JetBrains' "token usage is the most-used but not most insightful metric": activity metrics substitute for outcome metrics.
- The drop 68% → 26% may partly reflect a different (smaller) sample and question wording; the writer should flag it as directional.

### Gaps
- Atlassian report itself (PDF) not read; no agent-specific figures found.

## 6. LeadDev AI Impact Report 2026 — media/events, engineering leaders

### Takeaway
LeadDev (591 engineering leaders) is the closest match to JetBrains' manager findings: only 31% measure AI impact (18% previous year), 68% name lack of clear metrics as biggest AI challenge, and 58% say token usage metrics are ineffective — directly confirming JetBrains' "token usage is most-used but not most insightful".

### Cited Findings
- 591 engineering leaders surveyed — [LeadDev, "AI adoption has left strategy behind"](https://leaddev.com/ai/ai-adoption-has-left-strategy-behind)
- 70% of teams adopted AI developer tools "widely or completely"; 26% report "major productivity gains"; only 31% measure them; 58% say token usage metrics are ineffective; 62% expect fewer junior engineers hired — [LeadDev AI Impact Report 2026 landing page](https://leaddev.com/the-ai-impact-report-2026/)
- 68% name lack of clear metrics as biggest AI challenge; 46% adopted formal AI policy guidelines; 54% say their AI-governance responsibility grew (34% in 2025); fewer junior hires 62% (54% a year earlier) — [LeadDev, "AI adoption has left strategy behind"](https://leaddev.com/ai/ai-adoption-has-left-strategy-behind)
- Measurement 18% → 31% year over year — [LeadDev](https://leaddev.com/ai/ai-adoption-has-left-strategy-behind) (per search summary; the fetched article confirms 31%, the 18% comes from search summary)

### Inferences
- LeadDev's 31% measuring ≈ JetBrains' 38% of tech managers not tracking — different direction of the question, but both show most orgs lack robust measurement (LeadDev is more pessimistic: 69% do not measure).

### Gaps
- Fieldwork period and full report gated; no agent or security figures available.

## 7. Docker State of Agentic AI (Feb 2026) — vendor; State of App Dev 2026 not found

### Takeaway
Docker (800+ developers, platform engineers, decision-makers; 2026-02-20) supports JetBrains on organisational concerns about agents: security is #1 scaling challenge (40%), 76% worry about vendor lock-in, 33% report orchestration difficulties. A 2026 State of Application Development report was not found.

### Cited Findings
- "More than 800 developers, platform engineers, and technology decision-makers"; posted 2026-02-20; fieldwork not stated — [Docker blog](https://www.docker.com/blog/state-of-agentic-ai-key-findings/)
- 60% of organizations have AI agents in production; 94% view building agents as strategic priority — [same](https://www.docker.com/blog/state-of-agentic-ai-key-findings/)
- 40% cite security as #1 challenge in scaling agentic AI; 45% struggle to ensure tools are secure and enterprise-ready — [same](https://www.docker.com/blog/state-of-agentic-ai-key-findings/)
- 33% report orchestration difficulties; 79% run agents across two or more environments — [same](https://www.docker.com/blog/state-of-agentic-ai-key-findings/)
- 76% concerned about vendor lock-in (France 88%, Japan 83%, UK 82%) — [same](https://www.docker.com/blog/state-of-agentic-ai-key-findings/)
- 85% familiar with MCP, but most report security/configuration/manageability issues — [same](https://www.docker.com/blog/state-of-agentic-ai-key-findings/)
- Note: Docker's survey covers agents *built* by organisations (agentic apps), not only coding agents — [same](https://www.docker.com/blog/state-of-agentic-ai-key-findings/)

### Inferences
- Security as #1 (40%) is lower than JetBrains' "half of companies", but measured differently (single #1 choice vs top concern).

### Gaps
- No Docker State of Application Development 2026 edition found; 2025 edition (4,500+ respondents) exists — [Docker blog 2025](https://www.docker.com/blog/2025-docker-state-of-app-dev/).

## 8. Other: DORA

### Takeaway
No DORA 2026 report found. The 2025 DORA "State of AI-assisted Software Development" (~5,000 respondents, June 13 – July 21, 2025) is the latest: ~90% use AI at work, 30% little/no trust in AI code, and AI is an "amplifier" of existing organisational strengths/weaknesses.

### Cited Findings
- ~5,000 technology professionals; fieldwork June 13 – July 21, 2025; ~90% use AI at work; 30% report little or no trust in AI-generated code; AI amplifies org strengths and weaknesses; DORA AI Capabilities Model with seven capabilities (version control, code review, standards) — [Google blog DORA 2025](https://blog.google/technology/developers/dora-report-2025/); [DORA 2025 report PDF](https://services.google.com/fh/files/misc/2025_state_of_ai_assisted_software_development.pdf) (search summary; not fetched)

### Gaps
- DORA 2026 edition not found in searches as of 2026-12-20.

## 9. Cross-check against JetBrains 2026 headline findings

### Takeaway
Most JetBrains headlines are confirmed in direction by at least two independent (though all vendor-linked) surveys. The main nuances: debugging is a common AI use case elsewhere (not avoided), trust is conditional rather than low, and no other survey measures "share of tasks delegated to agents" or "code ownership" directly.

### Cited Findings
- **AI is the norm**: confirmed — SO 2026 17.2% use no AI tools ([IT Brief](https://itbrief.co.uk/story/stack-overflow-survey-shows-developers-trust-ai-with-caveats)); Atlassian 95% orgs use AI ([InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026)); LeadDev 70% wide/complete adoption ([LeadDev](https://leaddev.com/the-ai-impact-report-2026/)).
- **Agents in >60% of tasks for half of employed devs**: directionally supported — SO pulse 37% daily agent use at work ([SO](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)); Octoverse >40% of Sept PRs agent-started ([GitHub](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)); Sonar AI assists 65% of committed code ([Sonar](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)). No other survey uses the "share of tasks" metric.
- **Guideline files most common practice**: only indirect support — Octoverse 8x commits for new repos with agent configuration file ([GitHub](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)); Sonar: only 23% have AI-specific guidelines or automated checks ([Sonar](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)).
- **Specs + verification**: supported — SO: project goals/requirements most trusted context (85%) ([SO](https://stackoverflow.blog/2026/10/06/the-results-of-the-2026-developer-survey-are-here/)); Sonar: unclear requirements top toil (37%), 77% say verification tools raise trust ([Sonar](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)).
- **Shift to reviewing/correcting**: strongly confirmed — Sonar 53% review more than create (18% pre-AI); GitLab 85% bottleneck moved to review/validation ([GitLab](https://about.gitlab.com/press/releases/2026-06-23-gitlab-research-reveals-organizations-are-generating-ai-code-faster-than-they-can-control-it/)); Atlassian 65% correct AI output, 49% 4+ h/week managing AI ([InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026)).
- **Avoid delegating debugging and code review**: partly contradicted for debugging — SO 63.8% use AI for debugging/troubleshooting/refactoring ([SO AI page](https://survey.stackoverflow.co/2026/ai)); for code review, Octoverse shows AI-assisted code review usage +90% YoY ([GitHub](https://blog.github.com/news-insights/octoverse/octoverse-commits-pushes-reach-new-highs-in-2026-as-developers-build-with-agents/)). Consistent with JetBrains on risky ops: only 20% use AI for deploying/operating production ([SO](https://stackoverflow.blog/2026/10/06/the-results-of-the-2026-developer-survey-are-here/)); 60% block unapproved agent system changes ([SO pulse](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)).
- **46% less code ownership**: no direct equivalent; nearest is GitLab 43% cannot distinguish AI from human code ([GitLab](https://about.gitlab.com/press/releases/2026-06-23-gitlab-research-reveals-organizations-are-generating-ai-code-faster-than-they-can-control-it/)) and SO 17.1% avoid AI for fear of losing job skills ([SO AI page](https://survey.stackoverflow.co/2026/ai)).
- **Data privacy/security top org concern about agents**: supported with different numbers — Docker 40% security #1 ([Docker](https://www.docker.com/blog/state-of-agentic-ai-key-findings/)); SO pulse security #2 barrier after accuracy, 44% strongly agree ([SO](https://stackoverflow.blog/2026/05/27/agents-on-a-leash-agentic-ai-remains-mostly-monitored-at-work)); SO main survey only 13.0% avoid AI for privacy/security ([SO AI page](https://survey.stackoverflow.co/2026/ai)).
- **Large orgs struggle with governance/integration**: confirmed — GitLab 80% adopted faster than governance, 28% fully integrated tooling; SO 24% have official AI policy; LeadDev 46% formal AI policy; Sonar 35% use personal accounts (2026 edition).
- **38% of managers don't track AI impact; token usage most-used but not most insightful; net time gain valued but rarely tracked**: confirmed and sharper elsewhere — LeadDev only 31% measure, 58% call token metrics ineffective, 68% lack clear metrics ([LeadDev](https://leaddev.com/the-ai-impact-report-2026/)); Atlassian 42% of leaders have right metrics, 60% treat AI use as productivity signal ([InfoQ](https://infoq.com/news/2026/10/atlassian-devex-2026)); Sonar 36% measure and see results ([Sonar](https://www.sonarsource.com/company/press-releases/sonar-releases-2027-developer-survey-report/)); Atlassian's collapse in self-reported 10+ h savings (68% → 26%) shows why net time gain is hard to pin down.

### Inferences
- Methodology differs: SO is a self-selected open web survey of individuals (30k+); Octoverse is telemetry; Sonar/GitLab/Docker/Atlassian are vendor-commissioned panels (~800–1,600), often mixing developers with managers/buyers; LeadDev is leaders only. JetBrains (large, weighted, multi-country) sits closest to SO in breadth. Percentages are not directly comparable across sources.
- The common thread across all: adoption is no longer the question; verification, governance and measurement are. That consensus is robust because it appears in sources with different commercial motives.

### Gaps
- No independent (non-vendor, academic) 2026 large-scale survey found in this pass.
- No 2026 survey found that directly measures "code ownership" or the share of tasks delegated to agents.

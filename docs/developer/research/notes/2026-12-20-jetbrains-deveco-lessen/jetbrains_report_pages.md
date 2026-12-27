# JetBrains State of Developer Ecosystem 2026 — report pages (AI and agentic development focus)

Note on how the chart numbers were recovered: the report site is a Next.js app whose charts load
client-side from `https://devecosystem.jetbrains.com/data/en__<id>.json` (2025 edition:
`https://devecosystem-2025.jetbrains.com/2025/data/en__<id>.json`). The ids were read from the
page payload (`"src":"general__…"`). Every chart number below comes from those JSON files, which
are the data behind the published charts, unless marked as page text or blog. Data-file URLs are
cited per finding. All values are percentages unless stated.

Vendor note: the AI page carries JetBrains product banners between findings ("JetBrains Air
Governance — Multiple AI tools. One place to manage them…", "JetBrains Air — Run any agent and
review every change…"), the Tools page a JetBrains IDE banner. These are sales copy, not survey
data. The JetBrains research blog posts also end with product sections (Air, JetBrains Central,
Junie CLI, ACP). Survey data and pitch are kept apart below.

## Q1 — AI section: tools, agents, practices, trust, delegation, review time, org concerns, adoption measures, ROI, satisfaction

### Takeaway
In 2026, AI tools and agents are the default: 96% of employed developers use at least one AI tool at work. Agents do most of the work for over half of agent users. Claude Code leads at 39%, ahead of GitHub Copilot at 21%. Project guideline files (AGENTS.md/CLAUDE.md) are the most common agent practice: 56–69% use them, rising with experience. The new bottleneck is review: 58% spend more time reviewing AI output, and 49% spend more than a quarter of their coding time on it. Organizations measure what is easy (tokens: 51% track it, 30% call it insightful) rather than what counts (net time gain: 28% track it, 39% call it insightful). Privacy and security top the reasons not to adopt autonomous agents, cited by 42–57% depending on company size.

### Cited Findings

**1.01 AI is now the norm**
- 96% of employed developers use at least one AI tool at work (big number on page). Page text: "AI is now standard practice… making AI adoption the norm rather than a differentiator." — [AI page](https://devecosystem.jetbrains.com/artificial-intelligence)

**1.02 The AI stack** — "Share of coding professionals who use each tool for work. Includes individual tools mentioned by at least 5% of respondents." The page claims "tool preferences vary notably by experience level", but the published data file holds only the overall shares, with no experience split.
- Anthropic Claude Code 39; GitHub Copilot 21; ChatGPT chatbot 17; OpenAI Codex 16; Anthropic Claude chatbot 16; Cursor 12; JetBrains Air / AI Assistant / Junie 9; OpenCode 7; Google Gemini chatbot 6; Google Antigravity 6 — [data ai_stack_experience](https://devecosystem.jetbrains.com/data/en__general__ai_stack_experience.json)
- Blog context (same survey): 90% of professional developers used AI coding agents at work at least weekly in May–July 2026, and 68% used them daily. Claude Code is the most-used tool for 31%, "an almost 80% conversion rate" from regular use. US Claude Code adoption is 47%. Claude Code adoption rose from 18% (Jan 2026, AI Pulse) to 39%. Codex rose from 3% to 16%, and its awareness from 27% to 65%. Copilot fell from 29% "a year ago" to 21%, with 79% awareness (86–90% in Europe/UK/US). "39% of GitHub Copilot users use it… in JetBrains IDEs." Cursor fell from 18% to 12% (China: 28% to 16%), with awareness of 75%. OpenCode is at 7% adoption and 42% mindshare. Antigravity holds 6%, with awareness up from 29% to 47%; in India 15% use it. JetBrains AI/Junie is at about 9% — [JetBrains Research blog, Aug 2026](https://blog.jetbrains.com/research/2026/08/ai-coding-agent-adoption-2026/)
- January 2026 AI Pulse (separate survey, >10,000 professional developers, raking-weighted to DevEco 2025): 90% regularly used at least one AI tool at work. 74% had adopted specialized AI dev tools beyond chatbots. Copilot: 76% awareness, 29% at work, 40% in companies of >5,000 employees. Cursor and Claude Code: 18% each. Claude Code: CSAT 91%, NPS 54. Codex 3%; ChatGPT chatbot 28%; Gemini 8%; Claude chatbot 7%; JetBrains AI Assistant 9%; Junie 5% — [JetBrains Research blog, Apr 2026](https://blog.jetbrains.com/research/2026/04/which-ai-coding-tools-do-developers-actually-use-at-work/)

**1.03 Experimentation continues** — "AI tools developers plan to try"
- Only 23% of employed developers don't plan to try any new tools in the next year (page text) — [AI page](https://devecosystem.jetbrains.com/artificial-intelligence)
- Plan to try: Claude Code 18; JetBrains Air / AI Assistant / Junie 15; OpenAI Codex 14; Claude chatbot 10; ChatGPT chatbot 7; GitHub Copilot 6 — [data experimentation](https://devecosystem.jetbrains.com/data/en__general__experimentation.json)

**2.01 Share of development work tasks done with AI agents in the past month** (employed developers who use coding agents)
- 0%: 2; 1–20%: 12; 21–40%: 13; 41–60%: 17; 61–80%: 21; 81–99%: 24; 100%: 9; don't know: 1. That gives 54% using agents for more than 60% of tasks. Page text: "More than half of employed developers are using AI agents in over 60% of their work tasks." — [data agent_percentage](https://devecosystem.jetbrains.com/data/en__general__agent_percentage.json)
- Related blog (same survey, share of *code*, not tasks): on average about 47% of code is fully agent-written, about 38% AI-assisted and about 27% manual (bucket midpoints, so the shares can sum above 100). "Over half… write less than 20% of their code manually". One in five writes zero code without AI. About 22% have more than 80% of their code agent-generated. Seniors: "about a quarter… generate… over 80%", more than juniors. Claude Code main users: 32% above 80%. Codex users: 42% above 80%, and 37% write no code without AI. Cursor users: 58% of code agent-generated on average, 28% above 80%. By main language: Go, JavaScript and TypeScript are highest at 54–55% agent-generated; Java and Python 48–51%; C/C++ 38%. East Asia: 32–35% above 80%, versus about 16% in Europe/UK. The cluster analysis found three groups. Agentic coders (about 31%) get 84% of their code from agents. AI-assisted coders (about 47%) get 40%. Manual coders (about 23%) get about 10% — [JetBrains Research blog, Aug 2026](https://blog.jetbrains.com/research/2026/08/how-much-code-do-developers-really-let-agents-write/)

**2.02 Agentic development practices, by years of experience** (employed developers who use coding agents; columns <3 yrs / 3–10 yrs / 11+ yrs)
- Project context and guidelines files: 56 / 64 / 69
- Spec-driven development: 44 / 52 / 58
- Modular skills: 44 / 53 / 56
- MCP integrations: 32 / 41 / 43
- Automated verification loops: 28 / 32 / 36
- Multi-agent orchestration: 26 / 27 / 29
- Simultaneously running multiple agents for different tasks: 25 / 26 / 28
- Using multiple agents for the same task: 18 / 16 / 14
- Prompting with voice: 11 / 8 / 9
- Scheduled automations: 9 / 9 / 9
- Launching and controlling agents from mobile apps: 8 / 9 / 10
- Other 0 / 1 / 1; None 7 / 6 / 8 — [data practices_agents_coding](https://devecosystem.jetbrains.com/data/en__general__practices_agents_coding.json)
- Page text: "It's all about context. Project guidelines (e.g. AGENTS.md, CLAUDE.md, .cursorrules) are the most common practice when using AI agents." Also: "More experienced developers don't just write prompts. They are more likely to give their agents guidelines, specs, and ways to verify their work." — [AI page](https://devecosystem.jetbrains.com/artificial-intelligence)

**2.03 The verdict on AI-generated code** — "Rates AI-generated solutions better than fully human-written code (top-2 box)" (<3 / 3–10 / 11+ yrs)
- Better than themselves: 61 / 53 / 48. Better than your average colleague: 51 / 50 / 50. Better than the average developer: 54 / 52 / 52. None: 26 / 31 / 34 — [data quality_agents](https://devecosystem.jetbrains.com/data/en__general__quality_agents.json)
- Page text, with finer experience buckets: "60% of developers with 1–2 years of experience say AI-generated solutions are somewhat or much better than their own, compared to 47% of those with 16+ years. The difference by seniority largely disappears when comparing AI agents with other people." — [AI page](https://devecosystem.jetbrains.com/artificial-intelligence)

**2.04 Why a company may not try autonomous AI coding agents in the next year, by organization size** (base: those who answered "Not sure" / "Somewhat unlikely" / "Very unlikely"; Small 1–50 / Medium 51–1,000 / Large 1,001+)
- Data privacy and security concerns: 42 / 53 / 57
- These tools are / would be expensive: 41 / 27 / 26
- No resources for investigating benefits and risks: 28 / 21 / 9
- IP rights concerns over generated code: 19 / 17 / 32
- Lack of knowledge about such tools in the company: 17 / 25 / 20
- Difficulty incorporating into existing workflows and systems: 17 / 23 / 32
- Distrust of new technologies: 11 / 10 / 16
- Coders don't see value: 11 / 10 / 19
- Slow, conservative adoption processes: 10 / 15 / 24
- Management doesn't see value: 8 / 16 / 7
- Don't know 3 / 5 / 6; Other 7 / 6 / 8 — [data autonomous_concerns](https://devecosystem.jetbrains.com/data/en__general__autonomous_concerns.json)
- Page text: "Half of developers say their company's biggest concern is data privacy and security… Smaller organizations tend to worry about the price tag, while larger ones face more governance and integration hurdles." — [AI page](https://devecosystem.jetbrains.com/artificial-intelligence)

**3.01 How often developers use AI at work for different tasks** (columns: every day / several times a week)
- Generating code 68/23; Code completion 55/21; Editing code across multiple files 55/24; Boilerplate 47/27; Agentic development of features or programs 45/23; Explaining bugs and offering fixes 42/33; Asking questions about software development 42/28; Code comments/docs 40/26; Commit messages 40/17; Checking code for potential issues 39/30; Improving/optimizing code 37/29; Generating tests 36/28; Performing code reviews 35/26; Explaining code 34/30; Learning 32/27; Brainstorming 32/27; Debugging code 32/28; Summarizing recent code changes 31/25 — [data workflow_tasks](https://devecosystem.jetbrains.com/data/en__general__workflow_tasks.json)

**3.02 AI benefits** (employed developers who regularly use at least one AI tool)
- Faster coding and development 76; Faster completion of repetitive tasks 74; Increased productivity 73; Faster learning of new technologies 59; Less mental effort 48 — [data benefits_2026](https://devecosystem.jetbrains.com/data/en__general__benefits_2026.json)

**3.03 Shifting developer work**
- "Share of developers spending more than a quarter of their coding time on" (last work week): Prompting AI 42; Reviewing AI output 49; Waiting on AI 31 — [data time_over_25pct](https://devecosystem.jetbrains.com/data/en__general__time_over_25pct.json)
- Frictions from using AI tools: More time spent reviewing code or other AI-generated artifacts 58; More time correcting or rewriting AI artifacts 42; Difficulty getting AI to produce what is expected 38; Difficulty identifying errors in AI-generated code 32; Waiting for AI to respond 29; Technical debt related to AI-generated code 23; Reduced confidence in overall codebase quality 23; Unclear authorship of code committed by others 16; Difficulty with flow state 15; Difficulty writing efficient prompts 15; Organizational overhead (access, extra tokens) 13; None 6 — [data frictions](https://devecosystem.jetbrains.com/data/en__general__frictions.json)
- SD Times cites the 58% figure on more review time as secondary confirmation — [SD Times](https://sdtimes.com/softwaredev/state-of-developer-ecosystem-report-2026/)

**3.04 Drawing the line on delegation** — "Share who are likely to delegate tasks to AI"
- Boilerplate 80; Writing tests 75; Prototyping 65; Project content (tasks, comments, descriptions) 63; Checking code for potential issues 62; Improving/optimizing code 61; Refactoring 60; Understanding recent code changes 52; Writing application logic code 50; Debugging 46; Performing code reviews 43 — [data delegation](https://devecosystem.jetbrains.com/data/en__general__delegation.json)
- Page text: "less likely to delegate tasks that require judgment and a deep understanding of the code, such as debugging or performing code reviews." — [AI page](https://devecosystem.jetbrains.com/artificial-intelligence)

**4.01 AI in the workplace** — "Share of coding professionals who use AI, by organization size" (Small / Medium / Large / org size unsure)
- Very high (81–100%): 54 / 41 / 35 / 29; High (61–80%): 20 / 25 / 25 / 12; Moderate: 12 / 16 / 15 / 16; Low: 9 / 8 / 13 / 27; Very low: 4 / 5 / 6 / 5; Not sure: 2 / 5 / 7 / 10 — [data ai_use_percentage](https://devecosystem.jetbrains.com/data/en__general__ai_use_percentage.json)
- Page text: "Two-thirds of developers say most coding professionals at their organizations are using AI developer tools… 54% of developers at small organizations say more than 80% of their colleagues are using AI, compared to 37% of developers at large organizations." The data file says 35 for large, not 37; the page text and the file differ. — [AI page](https://devecosystem.jetbrains.com/artificial-intelligence)

**4.02 Encouraging AI adoption** (columns: company uses the measure / found most useful among those whose company uses it; respondents picked up to three as most useful)
- Internal guidelines and policies on security, privacy and compliance boundaries 38/51
- Hands-on workshops on best practices 36/58
- Leadership support 33/49
- Internal AI champions/ambassadors 33/51
- Internal AI knowledge base 25/47
- Broad choice of AI tools and vendors 19/58
- Experimentation in low-risk environments 17/48
- Fast approval of and access to licenses 14/47
- AI adoption in OKRs/KPIs 13/28
- Collecting developer feedback and iterating on tooling 13/34
- Mandatory AI integration into workflows 12/27
- Pilot projects before rollout 12/36
- Dedicated work time for AI adoption 9/51
- Non-monetary recognition 6/20
- Monetary incentives 5/56
- I don't know 3; Other 1; None 19 — [data dx_orgmeasures](https://devecosystem.jetbrains.com/data/en__general__dx_orgmeasures_ai_encourage_usage_vs_useful.json)

**4.03 Observed ROI from AI adoption, by organization size** (managers aware of their company's DevProd/DX practices; Small / Medium / Large)
- Productivity gains 45/41/33; Faster delivery 45/38/29; "We don't measure ROI" 32/23/23; Quality improvements 28/23/16; Developer satisfaction 20/19/18; Cost savings 15/14/15; Customer satisfaction 12/10/7; I don't know 6/17/22; No measurable ROI observed 5/9/11; Other 1/1/1 — [data roi_company_size](https://devecosystem.jetbrains.com/data/en__general__roi_company_size.json)

**4.04 The measurement mismatch** (columns: used to assess AI impact / considered most insightful; base: managers whose company tracks AI impact)
- Token usage 51/30; Usage of AI tools (DAU/WAU) 50/32; AI-driven time savings 48/47; Expenditure on AI tools 41/27; ROI 38/35; % of committed code that is AI-generated 37/34; % of PRs AI-assisted 36/30; PR throughput 31/24; Developer satisfaction with AI tools 30/28; Deployment frequency 28/28; Net time gain per developer/team 28/39; Lines of code accepted 26/25; Perceived productivity gains 24/24; Rework rate 22/27; Suggestions accepted 21/22; Lead time for changes 18/18; % of tasks assigned to agents 18/16; Change failure rate 16/21; Efficiency of tokens spent 16/18; Ratio of time writing code vs. AI output verification 13/24; Human-equivalent hours (HEH) by agents 12/18; AI enablement training spend 11/5; Not sure –/12; Other 7/2 — [data metrics_used_vs_insightful](https://devecosystem.jetbrains.com/data/en__general__metrics_used_vs_insightful.json)
- Page big numbers (all managers): 38% don't track AI impact; 31% aren't sure; 4% haven't adopted AI tools. Text: "Token usage is the most used metric… 51%… only 30% consider it among the most insightful. Net time gain… 39% consider it insightful, but only 28% say their organization tracks it." — [AI page](https://devecosystem.jetbrains.com/artificial-intelligence)

**4.05 Satisfaction with ROI from AI spending, by organization size** (Small / Medium / Large)
- Very dissatisfied 4/2/5; Somewhat dissatisfied 8/12/11; Neutral 23/25/28; Somewhat satisfied 23/22/16; Very satisfied 30/17/17; Don't know 12/22/23 — [data roi_satisfaction](https://devecosystem.jetbrains.com/data/en__general__roi_satisfaction_company_size.json)
- Page text: "More than half of tech managers at small organizations are satisfied… compared to just 34% at large organizations… 40% of managers at organizations that don't measure ROI still say they're satisfied with it." — [AI page](https://devecosystem.jetbrains.com/artificial-intelligence)

**Fun fact:** 49% expect AGI within a decade, and only 14% say it will never happen — [AI page](https://devecosystem.jetbrains.com/artificial-intelligence)

**Attitudes and trends from the same survey (blog):** 79% believe employers will expect AI-tool proficiency, up from 59% in June–July 2024. 37% expect AI to decrease demand for developers (28% in 2024). "Nearly a quarter" expect full replacement (8% in 2024), and 37% of heavy agent users agree that full replacement is possible — [JetBrains Research blog, Oct 2026](https://blog.jetbrains.com/research/2026/10/dynamics-of-sentiment-and-attitudes-toward-ai-among-developers/)

### Inferences
- Summing the satisfied boxes gives small 53, medium 39, large 33. The page says 34 for large: likely rounding of unrounded values. Treat ±1 point as noise.
- Implied share of managers whose company tracks AI impact: 100 − 38 − 31 − 4 ≈ 27%. The 4.04 metric shares are therefore a share of roughly a quarter of managers.
- Guideline files (56–69%), specs (44–58%) and verification loops (28–36%) all rise with experience. Practitioners therefore treat agent context, specs and verification as markers of skill. Such scaffolding is the layer a tool like lighthouse provides: AGENTS.md, specs and plans, hooks and test gates.
- The review bottleneck (58% more review time; 49% spend over 25% of their time reviewing) matches the low willingness to delegate code review (43%) and debugging (46%). The human-review step is the scarce resource.
- Some measures have low uptake but a high "most useful" rating: broad tool choice 19% vs 58%, dedicated time 9% vs 51%, monetary incentives 5% vs 56%. Mandates and OKRs are both rare and rated low (12/27, 13/28).

### Gaps
- No experience split for 1.02 tool usage: the data file has only overall shares, although the page claims preferences vary by experience.
- No split by organization size for 2.02 practices or 3.03 frictions on the pages.
- No AI-output trust question as such: 2.03 measures perceived quality relative to humans, not trust.
- The base for the "managers" charts (n) is not published on the pages. None of the charts has an n.

## Q2 — Tools & Trends and Life & Work: Go, TypeScript, CI/CD, VCS, issue trackers, testing, code review, context switching, DX

### Takeaway
The 2026 Tools & Trends page covers only languages, software functionality, databases and clouds. CI/CD, version control, issue trackers and testing tools are absent from the 2026 (and 2025) web pages, so those numbers live only in the raw data. Go is at 16% usage (down from 20% in 2025). Go is the second-most-wanted language to adopt (8%) and the second-best paid (42% of Go users are top-quartile earners). TypeScript is at 43% and tops the Language Promise Index. Context switching is the #1 job challenge (26%) and grows with experience. "Too many tasks to switch between" is the #1 focus killer at 44%.

### Cited Findings
- Language usage over 10 years, 2017→2026: TypeScript 12, 17, 25, 28, 29, 34, 34, 37, 42, 43; Go 8, 12, 18, 19, 17, 19, 17, 18, 20, 16; Python 32→65 (65 in 2026, overtaking JavaScript at 59); Java 42; Rust 12 — [data pl_dynamics_large](https://devecosystem.jetbrains.com/data/en__general__pl_dynamics_large.json)
- Language Promise Index 2026 (third year; five-year growth, adoption intent and loyalty): "TypeScript tops the 2026 index, followed by Rust and Python." The index values themselves were not recoverable — [JetBrains Research blog, Nov 2026](https://blog.jetbrains.com/research/2026/11/state-of-developer-ecosystem-2026/)
- 1.03 Intend to adopt in the next six months: Not planning 63; Rust 10; Go 8; Python 5; C++, Kotlin, Swift, Java and TypeScript 4 each — [data languages_horizon](https://devecosystem.jetbrains.com/data/en__general__languages_horizon.json)
- 1.04 Functionality implemented: integrating with APIs/services 50; UI 48; providing APIs/services 45; application logic 43; integration with AI 36; data processing 31; "Automating software testing and quality assurance" 19 — [data functionality](https://devecosystem.jetbrains.com/data/en__general__functionality.json)
- Top-paid share (top quartile in country) by language: Rust 43; Go 42; C++ 32; Python 31; Kotlin 28; Shell 27; Java 26; TypeScript 26 — [data salary_group_share_by_language](https://devecosystem.jetbrains.com/data/en__general__salary_group_share_by_language.json)
- Databases: PostgreSQL rose 9 points to 59%; MySQL held at 54%. Clouds: AWS 39, Google Cloud 23, Azure 21 (page text) — [Tools page](https://devecosystem.jetbrains.com/tools-and-trends)
- Fun fact: 6% work with codebases of over one million lines — [Tools page](https://devecosystem.jetbrains.com/tools-and-trends)
- 3.01 Top-5 job challenges: Context switching 26; Understanding user requirements 25; Understanding other people's code 23; Improving technical skills 22; Communicating with other roles 22 — [data job_challenges](https://devecosystem.jetbrains.com/data/en__general__job_challenges.json)
- Context switching as a challenge by experience (none / <1 / 1–2 / 3–5 / 6–10 / 11–15 / 16+ yrs): 17 / 10 / 19 / 23 / 27 / 30 / 31 — [data job_challenges_code_yrs](https://devecosystem.jetbrains.com/data/en__general__job_challenges_code_yrs.json)
- 3.02 Focus factors (pick up to three; same buckets, then total): too many tasks to switch between 34/35/38/48/47/48/43, total 44. Meetings 14/20/29/36/40/45/48, total 36. Fatigue, total 31. Ambiguity of tasks, total 29. Requests for help, total 24. Work notifications, total 20 — [data ps_focus_code_yrs](https://devecosystem.jetbrains.com/data/en__general__ps_focus_code_yrs.json)
- Life & Work, other: 75% would choose their career again (architects, team leads and DevOps 82%; "Developer Productivity / Developer Experience Engineer" lowest at 66%) — [data job_career_choice_job_role](https://devecosystem.jetbrains.com/data/en__general__job_career_choice_job_role.json). 18% see their local job market as favorable (Japan 43%). 42% work remotely and 38% mainly from the office. Large organizations subsidize mental health benefits at 45%, small ones at 11% — [Life & Work page](https://devecosystem.jetbrains.com/life-and-work)

### Inferences
- The blog finding that Go users report the highest agent-generated code share (54–55%, tied with JS/TS) is the most Go-specific agentic data point. It matters for a Go-and-TypeScript tool like lighthouse.
- The context-switching data supports a design that keeps developers out of task juggling (parallel agents, worktrees). It does not measure that effect.

### Gaps
- No CI/CD, version-control, issue-tracker, testing-framework or code-review-tool charts on the 2026 or 2025 web pages (checked by text and payload search on both sites). They may exist in the raw data download, which was not analysed.
- Language Promise Index values: the chart data id was not in the page payload; only the ranking (TypeScript, Rust, Python) is recovered, from the blog.

## Q3 — Methodology: sample, weighting, biases

### Takeaway
The sample is 28,945 respondents from 198 countries, surveyed May–July 2026, with three-stage weighting. Recruitment used unbranded ads for the first time, which JetBrains says reduces the JetBrains-user bias but makes comparison with earlier years uneven. China Mainland is the largest country group at 20%. The 2025→2026 trends below therefore carry a method-change caveat.

### Cited Findings
- 28,945 developers from 198 countries, May–July 2026. 535 questions, shown by survey logic and randomized; about 30 minutes on average. 91 data-cleaning criteria ("almost double" last year). Nine languages — [Methodology](https://lp.jetbrains.com/developer-ecosystem-2026-methedology/)
- Respondents by country: China Mainland 20; US 14; India 12; Japan 7; Brazil, Germany and UK 3 each; Russia, Kenya, Australia, South Korea, Canada and France 2 each. Experience: <1 yr 9; 1–2 yrs 15; 3–5 yrs 22; 6–10 yrs 22; 11–15 yrs 12; 16+ yrs 16; none 4. Gender: 91% male, 6% female — [Methodology](https://lp.jetbrains.com/developer-ecosystem-2026-methedology/)
- Recruitment via X, Facebook, Instagram, Reddit, Quora, BiliBili, Zhihu, IT Media and JetBrains' own channels. "This year, we advertised using unbranded creatives. This significantly reduced the positive bias toward JetBrains' product users… but it also led to some discrepancies with data from previous years." — [Methodology](https://lp.jetbrains.com/developer-ecosystem-2026-methedology/)
- Weighting has three stages. (1) Estimated professional-developer population per region, over 20 regions with at least 300 external responses each. (2) Students and unemployed forced to 17% per country. (3) A system of 30+ linear equations on language shares and JetBrains usage/awareness, solved with Goldfarb–Idnani minimum-variance weights. On top, JetBrains users are down-weighted by ×0.9 for "lingering bias" — [Methodology](https://lp.jetbrains.com/developer-ecosystem-2026-methedology/)
- Research-blog analyses use "professional developers" (about 90% of whom are Developer/Programmer/SWE) and quote ">15,000 professional developers". This base differs from the report pages' "employed developers" and "coding professionals" — [JetBrains Research blog, Aug 2026](https://blog.jetbrains.com/research/2026/08/ai-coding-agent-adoption-2026/)
- The methodology page's HTML title still reads "Methodology - State of Developer Ecosystem Report 2025": a template leftover, while the content is 2026 — [Methodology](https://lp.jetbrains.com/developer-ecosystem-2026-methedology/)

### Inferences
- The AI-page charts use different bases: employed developers, agent users only, regular AI users, managers aware of DX practices, or companies that track AI impact. Never compare percentages across charts as if they shared one denominator.
- China (20%) and East Asia show the most agentic coding in the blog. Global averages are thus partly shaped by the regional weighting.
- The survey is run by a vendor of AI agents and IDEs (Air, Junie). The questions on tools and "plan to try" (JetBrains Air at 15% plan-to-try) deserve extra caution, even with the ×0.9 correction.

### Gaps
- No margins of error or per-chart n are published.

## Q4 — 2025 edition comparison (trends 2025→2026)

### Takeaway
Where the same question exists, the direction is clear. Claude Code rose from 4% to 39%, Copilot fell from 30% to 21%, and ChatGPT fell from 41% to 17%. Willingness to delegate rose sharply: app logic 18%→50%, tests 53%→75%, code review 34%→43%. In 2025, firms were still mostly in pilot or partial rollout. The bases and wording differ, and the 2026 recruitment was unbranded, so treat the trends as directional.

### Cited Findings
- 2025: AI tools *regularly used for coding and development* (share of the whole population): ChatGPT apps 41; GitHub Copilot 30; Cursor 13; JetBrains AI Assistant 13; DeepSeek 10; Gemini apps 9; Claude apps 8; Junie 5; Claude Code 4; None 9 — [2025 data usage_ai_coding](https://devecosystem-2025.jetbrains.com/2025/data/en__general__usage_ai_coding_imputed_final2.json). In 2026 the comparable figures (coding professionals, for work) are Claude Code 39, Copilot 21 and ChatGPT chatbot 17 (see 1.02).
- 2025 big numbers: 85% regularly use AI tools for coding; 62% use at least one AI coding assistant, agent or editor; 68% anticipate AI proficiency will become a job requirement; 88% of AI users save more than one hour per week; 19% save 8 or more hours. Only 1% expressed no concern — [2025 AI page](https://devecosystem-2025.jetbrains.com/2025/artificial-intelligence) (values from the page payload)
- 2025 delegation (would still do it myself / not sure / would delegate): application logic 56/26/18; debugging 47/26/26; code reviews 38/28/34; refactoring 32/32/36; writing tests 21/26/53; boilerplate 13/17/70 — [2025 data ai_coding_delegate](https://devecosystem-2025.jetbrains.com/2025/data/en__general__ai_coding_delegate.json). 2026 (likely to delegate): app logic 50, debugging 46, code review 43, refactoring 60, tests 75, boilerplate 80 (see 3.04).
- The blog states the same trend with slightly different 2025 baselines. Writing application logic went from 18% to 50%. Tests went from 50% to 75%. Refactoring went from 38% to 60%. Code review went from 33% to 43%. Holding out on debugging went from 76% to 54% — [JetBrains Research blog, Oct 2026](https://blog.jetbrains.com/research/2026/10/dynamics-of-sentiment-and-attitudes-toward-ai-among-developers/). The blog's 2025 values for tests (50 vs 53), refactoring (38 vs 36) and debugging holdouts (76 vs 73 = 47+26) differ from the 2025 page data, probably because the bases differ (professional developers vs all respondents).
- 2025 biggest concern about AI (single choice): quality of generated code 23; limited understanding of complex code 18; privacy and security 13; negative effect on own skills 11; lack of context awareness 10; job security 9; costs 5; IP 5; poor workflow integration 3 — [2025 data concerns_ai_coding](https://devecosystem-2025.jetbrains.com/2025/data/en__general__concerns_ai_coding.json). This is not the same question as 2026's 2.04 (a company's reasons not to adopt autonomous agents, multi-select).
- 2025 benefits: increased productivity 74; faster repetitive tasks 73; less time searching 72; faster coding 69; faster learning 65; less mental effort 51 — [2025 data ai_benefits](https://devecosystem-2025.jetbrains.com/2025/data/en__general__ai_benefits.json). In 2026: faster coding 76, repetitive 74, productivity 73, learning 59, less mental effort 48.
- 2025 company AI adoption stage: none 9; exploratory 21; pilot 27; partial 30; extensive 14. Page text: "the leap to full integration remains rare" — [2025 data level_ai_adoption](https://devecosystem-2025.jetbrains.com/2025/data/en__general__level_ai_adoption_in_company.json)
- 2025 productivity metrics used (tech managers): developer engagement 32; developer satisfaction 32; not sure 30; deployment frequency 21; lead time 19; change failure rate 14. "66% of developers don't believe or aren't sure that current metrics reflect their real contribution." — [2025 data dx_org_prod_metrics](https://devecosystem-2025.jetbrains.com/2025/data/en__general__dx_org_prod_metrics_grouped.json); [2025 Productivity page](https://devecosystem-2025.jetbrains.com/2025/productivity)

### Inferences
- The 2025 report had no agent-practice, agent-task-share or AI-ROI-metric questions. In 2026, the guideline-file, spec, verification and token-metric questions are new, so there is no trend for them.
- The 2025 top concern was code quality (23%). In 2026, 58% report more review time and 23% report AI-related tech debt. The quality concern has turned into review workload.

### Gaps
- The 2025 tool question ("regularly use… out of population") and the 2026 one ("coding professionals who use each tool for work") have different bases. The changes are directional, not exact.
- A 2025 equivalent of the review/correction time share (3.03) and of org measures (4.02) was not found on the 2025 pages.

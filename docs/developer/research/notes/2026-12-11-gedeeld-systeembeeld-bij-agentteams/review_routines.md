# Review routines for shared understanding in agent-heavy teams

Scope: (1) the problem — loss of shared understanding ("comprehension debt", "cognitive debt", "intent debt") when agents write most code; (2) deliberate recurring routines that counter it. Research date: 11 December 2026. Material from before 2025 is marked **[older]**. Each finding is tagged **[evidence]** (study with data), **[preprint]**, **[practitioner]** (experience report or opinion) or **[vendor]** (written by a tool seller).

## 1. What evidence (2024–2026) shows that agent-written code erodes team understanding?

### Takeaway
The direct evidence is thin but points one way. The Anthropic RCT (Jan 2026, n=52) found a 17-point comprehension gap for AI-assisted learners, and the gap was largest in debugging. The MIT "Your Brain on ChatGPT" EEG study (n=54) found lower engagement and recall. METR (n=16) found that developers misjudge their own AI productivity. The team-level concept of "cognitive debt" (Storey, 2026) rests mostly on anecdote and theory. Its author says measuring it is still an open research question.

### Cited Findings
- **[evidence]** Anthropic RCT, published 29 Jan 2026: 52 mostly junior engineers learned the unfamiliar Python async library Trio. The AI group averaged 50% on the follow-up quiz and the hand-coding group 67%. The largest gap was on debugging questions. The AI group's speed gain was not statistically significant. — [Anthropic research](https://www.anthropic.com/research/AI-assistance-coding-skills); [arXiv 2601.20245](https://www.arxiv.org/pdf/2601.20245)
- **[evidence]** The same study found that the interaction pattern mattered. Participants who asked conceptual or follow-up questions retained more. Those who delegated code writing retained less. The paper groups this into three higher-retention and three lower-retention patterns. — [Anthropic research](https://www.anthropic.com/research/AI-assistance-coding-skills)
- **Caveat:** InfoQ notes that the study measured comprehension immediately after the task, not long-term skill. It also covers learning a new library, not maintaining an existing system. — [InfoQ](https://www.infoq.com/news/2026/02/ai-coding-skill-formation)
- **[practitioner]** Addy Osmani (O'Reilly Radar, 13 Apr 2026) reports that wholesale delegators score below 40% on comprehension and conceptual users above 65%. **No source is given for these figures, so treat them as unverified.** He defines comprehension debt as "the growing gap between how much code exists in your system and how much of it any human being genuinely understands." He also argues that velocity, DORA metrics, PR counts and coverage cannot detect it. — [O'Reilly Radar](https://www.oreilly.com/radar/comprehension-debt-the-hidden-cost-of-ai-generated-code/)
- **[preprint/evidence]** MIT Media Lab, "Your Brain on ChatGPT" (Kosmyna et al., Jun 2025): 54 students wrote essays with an LLM, with a search engine, or with no tools, while EEG recorded brain activity. The LLM group showed the weakest connectivity and the lowest sense of ownership, and struggled to quote their own essays. Participants who wrote unaided first and switched to the LLM later stayed more engaged. The study is small, not peer reviewed and about essay writing, not code. — [MIT Media Lab](https://www.media.mit.edu/publications/your-brain-on-chatgpt/); [arXiv 2506.08872](https://arxiv.org/abs/2506.08872)
- **[evidence]** METR RCT (Jul 2025): 16 experienced open-source developers did 246 tasks in their own repos and took 19% longer when AI was allowed. They had forecast a 24% speedup and still believed afterwards that AI had made them 20% faster. METR calls this a snapshot of early-2025 tools. — [METR](https://metr.org/blog/2025-07-10-early-2025-ai-experienced-os-dev-study/); [arXiv 2507.09089](https://arxiv.org/pdf/2507.09089). Relevance: the developers' felt progress did not match the measurement, which is the same blind spot comprehension debt relies on.
- **[evidence, survey]** DORA 2025, *State of AI-assisted Software Development* (23 Sep 2025, ~5,000 respondents): about 90% use AI at work. AI is now associated with higher throughput but still with instability. About 30% have little or no trust in AI-generated code. The report's central framing is "AI as amplifier": it magnifies existing strengths and dysfunctions. Gains depend on loose coupling and fast feedback. It also introduces a "DORA AI Capabilities Model". — [Google blog](https://blog.google/technology/developers/dora-report-2025/); [report PDF](https://services.google.com/fh/files/misc/2025_state_of_ai_assisted_software_development.pdf); [InfoQ](https://infoq.com/news/2026/03/ai-dora-report/)
- **[theory/preprint]** Margaret-Anne Storey, "From Technical Debt to Cognitive and Intent Debt" (arXiv 2603.22106, Mar 2026), proposes a Triple Debt Model. Technical debt lives in code, cognitive debt in people, and intent debt in externalised knowledge such as missing rationale. Fowler quotes her definition: cognitive debt "accumulates when shared understanding of the system erodes faster than it is replenished." — [arXiv](https://arxiv.org/abs/2603.22106); [Fowler fragment 2 Apr 2026](https://martinfowler.com/fragments/2026-04-02.html)
- **[practitioner/anecdote]** Storey's blog (9 Feb 2026) describes a student team in an entrepreneurship course that was stuck by week 7–8: "no one on the team could explain why certain design decisions had been made". Her verdict: "They had accumulated cognitive debt faster than technical debt, and it paralyzed them." She bases the concept on Naur's "programming as theory building". — [margaretstorey.com](https://margaretstorey.com/blog/2026/02/09/cognitive-debt/)
- **[practitioner]** Storey with Abi Noda (Engineering Enablement newsletter, 22 Apr 2026) says the evidence is mostly anecdotal and that measuring cognitive debt is an open research question. — [getdx newsletter](https://newsletter.getdx.com/p/cognitive-debt-the-hidden-risk-in)
- **[preprint, observational]** Agarwal, Miller, Kästner and Vasilescu, "3100 Opinions on Code Review in an AI World" (arXiv 2607.07980, Jul 2026). They coded 3,100 of 38,709 grey-literature documents into a causal model of 26 constructs. On public GitHub, agent-authored PRs were reviewed less often, merged several times faster and discussed less. The authors warn that these trends reverse under other analysis choices. Practitioners disagree on whether agent code "quietly erodes the understanding that [review] once built". The paper's core claim is that how teams structure review, not the AI, determines the sign of the effect. — [arXiv 2607.07980](https://arxiv.org/abs/2607.07980)
- **[position paper]** Mehra et al., "Agents That Teach" (arXiv 2607.06101, accepted at ASE '26 NIER), argue that agentic coding silently erodes unpracticed skills ("Knowledge Debt"). They argue that incidental learning must be designed back into the workflow. The paper reports no empirical data. — [arXiv 2607.06101](https://arxiv.org/abs/2607.06101)
- **[practitioner]** Fowler (fragment, 13 Feb 2026) maps cognitive debt onto his technical-debt metaphor. A team either keeps "paying interest", so changes get harder, or pays down the principal through an explicit investment in learning. He notes these costs apply to LLMs as well as humans. — [martinfowler.com](https://www.martinfowler.com/fragments/2026-02-13.html)
- **[practitioner]** Rachel Laycock, Thoughtworks CTO (25 Feb 2026), reports from the Feb 2026 Future of Software Development retreat. She says AI is "increasing cognitive load rather than reducing it", with reports of fatigue and decision fatigue. — [Thoughtworks](https://www.thoughtworks.com/insights/articles/reflections-future-software-engineering-retreat)
- **[practitioner]** Fowler (fragment, 27 May 2026): running many agents in parallel does not scale, because "the parallelisation of human attention does not scale". — [martinfowler.com fragments](https://martinfowler.com/fragments/2026-05-27.html)
- **[practitioner]** Simon Willison: "when we lose track of how code written by our agents works we take on cognitive debt". When core logic becomes opaque, "we can no longer confidently reason about it, which makes planning new features harder." — [Willison, Interactive explanations](https://simonwillison.net/guides/agentic-engineering-patterns/interactive-explanations/)

### Inferences
- The only controlled evidence (Anthropic, MIT, METR) concerns individuals on short tasks. No study measures the long-term loss of *team* system understanding in a codebase written mostly by agents. The team-level claim is plausible, because it follows from the individual findings plus Naur's theory-building view, but it is not demonstrated.
- The most consistent finding is that *how* a person uses AI matters more than whether they use it. Active, question-driven use preserves understanding and passive delegation erodes it. That supports routines that force active engagement, such as explaining, predicting or drawing, over routines that only show output.
- METR's perception gap suggests that self-assessment ("I still understand this") is unreliable. A routine needs an external check, such as explaining to someone else or answering a question cold.

### Gaps
- No longitudinal or team-level study of cognitive debt was found. Storey herself calls measurement open.
- I did not read the DORA AI Capabilities Model's list of capabilities in detail, so I cannot say whether it includes a shared-understanding practice.
- I found no GitHub research report on skill formation specifically.
- Osmani's below-40% and above-65% figures could not be traced to a source.

## 2. Which teams describe concrete routines for rebuilding shared understanding?

### Takeaway
Concrete published routines exist, but all are practitioner proposals or single-team reports, with no measured outcomes. The common forms are:
- a weekly 30–45-minute session where someone who did not write the code explains recent changes, with a rotating explainer;
- agent-generated walkthroughs or explanations of a codebase;
- curated "tours" that link intent to code;
- agent-produced demo videos attached to PRs.

The Stemmildt routine (fixed diagram per pipeline run, PR videos, weekly review of fixed views) could not be retrieved, but its parts each have published precedents.

### Cited Findings

**Benedikt Stemmildt (hackers&wizards)**
- The LinkedIn post "Build that shared picture" could not be retrieved: LinkedIn blocks automated fetches (HTTP 999), and no search engine indexes the phrase. Its content in this research rests only on the description in the assignment. That description says the post proposes an architecture diagram per pipeline run drawn the same way every time, agent click-through videos attached to PRs, and a weekly review of fixed architecture views (deployment, module) plus those videos.
- What could be verified: Stemmildt is Founder & Co-CEO of hackers&wizards (Hamburg). The company runs AI training and mentoring for engineering and product teams. — [hackers&wizards](https://www.hackersandwizards.dev/team/benedikt-stemmildt/); [personal site](https://benedikt.stemmildt.com/)

**Weekly "explain code you didn't write" sessions**
- **[practitioner, older]** Box code review workshops (Nicholas C. Zakas, archived 2016). Each week someone is assigned "to look at code that they didn't write and explain it to the team", and "the whole team walks through that code together". The subject is often a feature or file with several contributors, not one PR. The team notes patterns it likes or dislikes. The format does not block delivery, because code does not wait for the meeting to merge. "Confusing code is really easy to notice and dissect in this type of meeting." Duration is not stated. — via [Jamund Ferguson, DEV](https://dev.to/xjamundx/some-thoughts-on-code-review-in-the-ai-age-part-1-2k3m)
- **[practitioner]** Ferguson reports a similar routine at PayPal under engineering manager Rose Elliot. Notes from the session became follow-up issues in the tracker, and asynchronous code review and linting continued alongside it. He reframes these workshops as the answer to AI-era review: the value is "building a team's collective mental model", not catching bugs. — [DEV](https://dev.to/xjamundx/some-thoughts-on-code-review-in-the-ai-age-part-1-2k3m)
- **[vendor]** Covate, "A Code Reading Routine for AI-Heavy Teams" (updated 16 Aug 2026). Its parts:
  - Weekly, 30–45 min: the team reads the week's changes as diffs, and each person brings one change they cannot explain.
  - Explainer rotation: about 2 min per significant change. A non-author explains what it does, why this approach, and its edge cases.
  - Weak-spot list: a shared, ranked list of concepts the team keeps getting wrong.
  - "Understanding debt" list: the changes nobody could explain.
  - Quarterly, about 1 hour: the team reads one core module top to bottom, and nobody writes code.

  The article does not test the routine, and its publisher sells a quiz tool. — [Covate](https://covate.org/learn/code-reading-routine-for-ai-heavy-teams)
- **[practitioner]** ForgeFlows (DEV) proposes a 30-min weekly "architecture sync" that shrinks as surprises become rare. It adds a one-sentence "context" comment on AI-generated functions that records why the function exists. — [DEV](https://dev.to/forgeflows/keeping-ai-generated-code-clean-the-architecture-problem-4601)
- **[practitioner]** Kunal Ganglani proposes a 30-min weekly review of the 2–3 most significant AI-generated changes. The review checks architectural fit, not correctness, and every AI PR carries a "prompt summary". — [kunalganglani.com](https://www.kunalganglani.com/blog/ai-coding-tools-team-workflow-impact)

**Agent-generated explanations (the "explain the change" family)**
- **[practitioner]** Simon Willison's **Linear walkthroughs** (Agentic Engineering Patterns guide, after Feb 2026). He asks a fresh agent session to read the source, plan a linear walkthrough, and write `walkthrough.md` with his tool Showboat. `showboat note` adds commentary, and `showboat exec` pulls in real code through shell commands, so snippets are not copied by hand and cannot be hallucinated. — [Willison, Linear walkthroughs](https://simonwillison.net/guides/agentic-engineering-patterns/linear-walkthroughs/)
- **[practitioner]** Willison's **Interactive explanations**. In a fresh session he turns the walkthrough into an animated HTML explainer of an algorithm. A linear walkthrough explained structure but not the intuition behind the algorithm, and the animation made it "click". This is worth doing when details matter. For simple code, a quick test and a glance at the code is enough. — [Willison, Interactive explanations](https://simonwillison.net/guides/agentic-engineering-patterns/interactive-explanations/)
- **[preprint, no evaluation]** Storey, "Cognitive Tours: Making Understanding a Deliverable in AI-Assisted Development" (arXiv 2611.08456, 5 Nov 2026, submitted to the ICSE 2027 demo track). A tour is a curated path that links user needs, design decisions, code, tests and open questions. AI skills audit existing tours for staleness and suggest new waypoints. Humans decide what matters, verify the links and write the narrative, which deliberately keeps "productive friction". The paper reports no user study yet, only a proposed evaluation agenda. — [arXiv 2611.08456](https://arxiv.org/abs/2611.08456)

**Demo / acceptance videos on PRs**
- **[vendor docs]** Cursor cloud agents (changelog 24 Feb 2026) produce "merge-ready PRs with artifacts (videos, screenshots, and logs)". Embedding them in the GitHub PR description is opt-in, through the setting "Allow posting artifacts to GitHub". An earlier forum report said the artifacts were viewable only inside Cursor. — [Cursor changelog](https://cursor.com/changelog/02-24-26); [Cursor docs](https://cursor.com/docs/cloud-agent/capabilities); [forum thread](https://forum.cursor.com/t/cursor-cloud-agents-do-not-post-their-screenshots-or-videos-to-pr/152974)
- **[vendor]** PR Lens (Coldtea AI, open source) posts an animated architecture and data-flow diagram per PR in a bot comment. The diagram shows the PR's "blast radius": the services, routes, data stores and packages it touches. This is the closest found tool analogue to a diagram per pipeline run. — [AlphaSignal](https://alphasignal.ai/news/coldtea-ai-s-pr-lens-draws-animated-architecture-maps-for-ai-generated-code)

**Diagrams drawn the same way every time (diagrams as code)**
- **[practitioner, older]** Structurizr / C4 "models as code". A DSL workspace in version control renders diagrams, and the Structurizr CLI can export them. Codecentric's series argues that low-level diagrams go stale fast and should be generated from code. LikeC4 is a similar DSL. — [Structurizr docs](https://docs.structurizr.com/as-code); [codecentric](https://www.codecentric.de/en/knowledge-hub/blog/architecture-documentation-as-code-with-structurizr-and-asciidoctor-part-3-structurizr)
- **[position paper, older 2024]** "Towards Living Software Architecture Diagrams" (arXiv 2407.17990) argues for tools that show the actual architecture while still allowing manual edits. It notes that keeping documentation current still costs non-trivial effort. — [arXiv 2407.17990](https://arxiv.org/pdf/2407.17990v1)
- **[practitioner]** Neal Ford and Mark Richards (O'Reilly podcast) favour automation over meetings. An architecture description language serves as the shared description, and fitness functions check agent code in CI. — [O'Reilly](https://oreilly.com/radar/podcast/generative-ai-in-the-real-world-neal-ford-and-mark-richards-on-architecture-as-code-with-genai)

**Generic recommendations without cadence**
- **[practitioner]** Storey recommends:
  - at least one human fully understands each AI change before it ships;
  - "document not just what changed but why";
  - "regular checkpoints where the team rebuilds shared understanding" (code reviews, retros, knowledge-sharing sessions);
  - pairing, refactoring and TDD;
  - agents to summarise changes.

  She gives **no frequency and no owner**. — [margaretstorey.com](https://margaretstorey.com/blog/2026/02/09/cognitive-debt/); [getdx](https://newsletter.getdx.com/p/cognitive-debt-the-hidden-risk-in)
- **[practitioner]** At the Thoughtworks retreat (Feb 2026), attendees proposed tiering software by criticality and reviewing only where it matters. Where review moves elsewhere, teams may "(re)turn to pairing and trunk-based development" for maintainability and architecture decisions. Laycock's write-up does not discuss team rituals and reports no failed experiments. — [Thoughtworks](https://www.thoughtworks.com/insights/articles/reflections-future-software-engineering-retreat)
- **[practitioner]** Fowler: humans still have to "build useful abstractions in which to talk about what the code does", in the sense of a DDD Ubiquitous Language. Unmesh Joshi: "Good names cut through complexity and turn code into a schematic everyone can follow." — [Fowler fragment 2 Apr 2026](https://martinfowler.com/fragments/2026-04-02.html)

### Inferences
- Stemmildt's three parts each map onto a published practice:
  - the fixed diagram per run maps onto diagrams-as-code (Structurizr, C4) and per-PR maps (PR Lens);
  - the click-through video maps onto Cursor artifacts;
  - the weekly review maps onto the Box workshop.

  No source found combines all three into one routine.
- The routines split into two types. *Read-and-explain* routines (Box, Covate, Willison walkthroughs) force active engagement, which fits the Anthropic finding. *Show* routines (videos, diagrams) are cheap to produce but can stay passive unless someone has to explain or predict something from them.

### Gaps
- No named company (as opposed to a blog author) publicly reports a weekly architecture review built for AI-generated code with outcome data.
- No QCon, GOTO or Craft talk on such a routine was found in this pass. That is a search limit, not proof of absence.
- The Stemmildt post text is unverified.

## 3. Older precedents that apply

### Takeaway
The closest precedents are code-reading workshops (Box, 2016), diagrams-as-code (C4/Structurizr), and Team Topologies' rule of sizing a team's scope to its cognitive load. Architecture katas, Spotify practices, Cyrille Martraire's *Living Documentation*, the architecture advice process and ensemble review were **not** covered with sources in this pass.

### Cited Findings
- **[older]** Box code workshops, the weekly walkthrough of code that someone else wrote. Ferguson explicitly re-applies them to the AI era. — [DEV](https://dev.to/xjamundx/some-thoughts-on-code-review-in-the-ai-age-part-1-2k3m)
- **[older]** Team Topologies (Skelton and Pais): "limit the size of services or products to the cognitive load that the team can handle". Cognitive load follows Sweller (1988), with intrinsic and extraneous load. There is "not an exact measure but you can have a relative measure". — [InfoQ 2019](https://www.infoq.com/news/2019/07/team-topologies-cognitive-loa); [martinfowler.com bliki](https://martinfowler.com/bliki/TeamTopologies.html)
- **[older]** C4 model with four zoom levels (system, container, component, code) and Structurizr diagrams-as-code. — [freeCodeCamp](https://www.freecodecamp.org/news/how-to-create-software-architecture-diagrams-using-the-c4-model/); [Structurizr](https://docs.structurizr.com/as-code)
- Storey grounds cognitive debt in Naur's "programming as theory building" (1985): the program is a theory held in developers' minds. — [margaretstorey.com](https://margaretstorey.com/blog/2026/02/09/cognitive-debt/)
- Storey's readers suggest "living artifacts that teams actively engage with": tests that capture intent and continuously updated design docs. That is close to living documentation, but she does not cite Martraire. — [getdx](https://newsletter.getdx.com/p/cognitive-debt-the-hidden-risk-in)
- Fowler quotes Laura Tacho: "The Venn Diagram of Developer Experience and Agent Experience is a circle". Structure that helps humans also helps agents. — [martinfowler.com](https://www.martinfowler.com/fragments/2026-02-13.html)

### Inferences
- Team Topologies implies a sizing rule for an agent-heavy system: the scope the owner must understand should stay within that owner's cognitive load, whatever the number of agents. For a one-person maintainer, that argues for a small, fixed set of views that cover the whole system.

### Gaps
- Not covered with sources: architecture katas (Ted Neward), Spotify architecture practices, Martraire's *Living Documentation*, Andrew Harmel-Law's advice process and Architecture Advisory Forum (the search engine returned only legal "ADR" results), mob or ensemble review, ADR review cadence.

## 4. What makes such a routine stick or fail?

### Takeaway
The published claims agree: a strict short timebox (30–45 min weekly), a small fixed scope (2–3 changes, or one week of diffs), a rotating non-author explainer, a visible artefact that records what nobody could explain, and preparation that is automated or generated. The named failure modes are drift into a long meeting, use as a blame mechanism, being skipped in deadline weeks because nothing in the merge path forces it, and stale documentation. None of this is backed by outcome data.

### Cited Findings
- **[vendor]** Covate's named failure modes:
  - the routine becomes a blame mechanism;
  - it grows into a long meeting and overruns its timebox;
  - it is skipped in deadline weeks, "since nothing in the merge process forces it".

  Its keep-alive advice: strict timeboxes, let the team choose what to read first, and show the weak-spot and unexplained-change lists early, because they make the cost of the status quo visible within weeks. — [Covate](https://covate.org/learn/code-reading-routine-for-ai-heavy-teams)
- **[practitioner, older]** Box: the workshop does not block delivery, which is a reason it lasted. It replaced printed-code review meetings, which did not scale. — [DEV](https://dev.to/xjamundx/some-thoughts-on-code-review-in-the-ai-age-part-1-2k3m)
- **[practitioner]** PayPal variant: session notes become tracker issues, so the routine produces work and not only talk. — [DEV](https://dev.to/xjamundx/some-thoughts-on-code-review-in-the-ai-age-part-1-2k3m)
- **[practitioner]** ForgeFlows: a weekly sync should shrink over time as surprises become rarer. — [DEV](https://dev.to/forgeflows/keeping-ai-generated-code-clean-the-architecture-problem-4601)
- **[practitioner]** Storey: "Specifications and documents are not sufficient if they are not living artifacts that teams actively engage with." — [getdx](https://newsletter.getdx.com/p/cognitive-debt-the-hidden-risk-in)
- **[preprint]** Cognitive Tours split the work: AI flags staleness and proposes waypoints, and humans curate and write the narrative. The aim is to keep the artefact fresh while keeping "productive friction". — [arXiv 2611.08456](https://arxiv.org/abs/2611.08456)
- **[position paper, older 2024]** Keeping diagrams current costs non-trivial developer effort, so generate what can be generated. — [arXiv 2407.17990](https://arxiv.org/pdf/2407.17990v1); [codecentric](https://www.codecentric.de/en/knowledge-hub/blog/architecture-documentation-as-code-with-structurizr-and-asciidoctor-part-3-structurizr)
- **[practitioner]** Willison: match the depth of the explanation to the stakes. Simple code needs only a test and a glance, and only core logic needs a walkthrough or interactive explanation. — [Willison](https://simonwillison.net/guides/agentic-engineering-patterns/interactive-explanations/)
- **[practitioner]** Laycock: she no longer has time for unaided problem-solving unless she schedules it, so the time has to be scheduled explicitly. — [Thoughtworks](https://www.thoughtworks.com/insights/articles/reflections-future-software-engineering-retreat)
- **[vendor docs]** Cursor: artifacts reach the PR only with an opt-in setting. Without it, the video does not reach where the review happens. — [Cursor docs](https://cursor.com/docs/cloud-agent/capabilities)

### Inferences
- Several factors point the same way:
  - The routine competes with delivery and has no gate, so Covate's "skipped in deadline weeks" is the dominant risk.
  - Automated preparation lowers the cost of each session: a fixed diagram set rendered per run, videos already on the PR, a generated list of the week's changes.
  - A fixed, small set of views makes week-to-week drift visible, because the same picture changes.

  This is inference, not measured.
- A routine that only *looks* (watch videos, view diagrams) risks the passive mode that the Anthropic study links to low retention. Adding one active step per session counters it. Examples: "predict what this view will look like next week", "explain one unexplained change", "name one thing in this diagram that surprised you".

### Gaps
- No source reports an abandoned AI-era architecture review with reasons. "What failed" rests only on Covate's list, Box's older contrast and general docs-rot arguments.
- No data on the best size of the fixed set of views, or on weekly versus sprint cadence.

## 5. How do solo developers or very small teams (1–3 people) adapt this?

### Takeaway
For one person the knowledge-sharing role of review disappears. What remains is keeping the owner's own mental model current against many agents. The practices found are:
- the next-morning read of the diff;
- writing the intended behaviour down before reading the diff;
- a weekly 30-minute adversarial and drift pass;
- small diffs per agent;
- agent-generated walkthroughs of code the owner did not read.

All are practitioner or vendor posts.

### Cited Findings
- **[vendor]** Othman Shareef (Pyor, 20 Sep 2026), solo review routine:
  - do not merge; read the full diff next morning as the first task, in a different tool than the one you wrote it in;
  - write the intended behaviour down first and check the diff against that note, not against memory;
  - run an AI first pass and treat its findings as leads, not verdicts;
  - keep a personal checklist of failure modes you have actually shipped;
  - keep commits atomic;
  - buy a human review for auth, payments, destructive migrations, crypto and hard-to-reverse public APIs.

  The rationale: memory "autocompletes over what the code says". — [pyor.review](https://pyor.review/blog/solo-developer-code-review)
- **[practitioner]** Search summaries of solo-developer posts. **I did not open these individually, so verify before quoting:**
  - a weekly 30-minute session with an adversarial pass over the whole codebase plus a cleanup pass for duplication and drift, framed as "maintaining your mental model of the codebase";
  - scheduled weekly review skills, for example test-coverage changes compared with last week;
  - each agent ships "the smallest credible version" so diffs can be reviewed in minutes;
  - several agents produce different patterns for the same problem, and understanding erodes over weeks.

  — [bmdpat.com](https://bmdpat.com/blog/agentic-coding-review-bottleneck-solo-dev-2026); [boilerplatehub](https://boilerplatehub.com/blog/ai-generated-code-review-playbook); [devas.life](https://www.devas.life/how-i-fixed-55-bugs-in-a-week-by-making-my-monorepo-more-agent-friendly/)
- **[practitioner]** Willison is effectively a solo developer with agents. He runs walkthroughs in a *fresh* agent session on code he did not read, and generates interactive explanations for core algorithms only. — [Linear walkthroughs](https://simonwillison.net/guides/agentic-engineering-patterns/linear-walkthroughs/); [Interactive explanations](https://simonwillison.net/guides/agentic-engineering-patterns/interactive-explanations/)
- **[practitioner]** Fowler wonders whether two humans driving many agents would beat one programmer driving many agents, which is pairing at the orchestration level. — [martinfowler.com](https://www.martinfowler.com/fragments/2026-02-13.html)
- **[practitioner]** Fowler: parallel human attention does not scale. That caps the number of agents a single owner can keep a theory of the system for. — [Fowler fragment 27 May 2026](https://martinfowler.com/fragments/2026-05-27.html)

### Inferences
- For a solo maintainer, the "non-author explains" step of team routines can be replaced by the owner explaining code an agent wrote, which is the same active-recall mechanism. The check comes from a fresh agent session that writes a walkthrough, or from comparing the owner's prediction with a freshly generated view.
- A fixed set of views generated per run fits a solo setting especially well. Preparation costs nothing, and a weekly 15–30-minute look at "what changed in the same pictures" is the cheapest external check on the owner's model. No source reports doing exactly this solo.
- Storey's "at least one human fully understands each AI change" collapses to "the owner understands each change" for a single maintainer. With many agents that rule is likely infeasible per change, which argues for weekly sampling plus Willison-style depth only where the stakes are high.

### Gaps
- No study of solo developers with many agents and their comprehension over time.
- No published solo version of a weekly architecture-view review with video, Stemmildt-style.

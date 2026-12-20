# Essays van Steve Yegge (2026)

Bronnen: de kopieën op yegge.ai (Medium geeft 403), gelezen op 2026-12-19. Afbeeldingen in de essays (diagrammen, de confusion matrix, cockpit-screenshots) zijn niet gelezen, tenzij anders vermeld. De "AI Notes" op de catalogpagina's (`/listings/…`) zijn door een model geschreven, niet door Yegge; ze dienen hier alleen als metadata. Citaten zijn letterlijk; alles zonder aanhalingstekens is parafrase.

## Welcome to Gas Town (2026-01-01)

- URL: [yegge.ai](https://yegge.ai/essays/welcome-to-gas-town/), origineel [Medium](https://steve-yegge.medium.com/welcome-to-gas-town-4f25ee16dd04)
- Status: deels gelezen (inleiding, rollen, GUPP, molecules en NDI; slot met de vergelijking met k8s/Temporal niet)
- Kern: Gas Town is een orchestrator voor 20–30 Claude Code-instanties tegelijk, "Kubernetes and Temporal had an ugly baby". Het werk staat in Beads, als ketens ("molecules") die een crash of compactie overleven. Rollen: Mayor (concierge), Polecats (wegwerpwerkers), Refinery (merge queue), Witness (bewaker), Deacon met Dogs en Boot (patrouille op een daemon-hartslag).
- Merge: de Refinery merget "all changes, one at a time, to main. No work can be lost, though it is allowed to escalate."
- Toezicht: een daemon pingt de Deacon "every couple minutes"; Boot wordt "every 5 minutes" gewekt. GUPP: "If there is work on your hook, YOU MUST RUN IT." Omdat agents dat niet altijd doen, bestaat de "GUPP Nudge".
- Kosten: "Gas Town is also expensive as hell"; "you need multiple emails and siphons, it's all very silly."
- Toegang: wie niet minstens op Stage 7 van zijn acht AI-stadia staat, "will not be able to use Gas Town".
- Duurzaamheid: "Nondeterministic Idempotence": het pad is nondeterministisch, de uitkomst "eventually finishes, 'guaranteed', as long as you keep throwing agents at it". Maar ook: "Gas Town is not a replacement for Temporal."

## Software Survival 3.0 (2026-01-29)

- URL: [yegge.ai](https://yegge.ai/essays/software-survival-30/), origineel [Medium](https://steve-yegge.medium.com/software-survival-30-97a2a6255f7b)
- Status: grotendeels gelezen (zeer lange regels zijn na 500 tekens afgekapt)
- Kern: software overleeft als ze agents cognitie (tokens) bespaart: "Survival(T) ∝ (Savings × Usage × H) / (Awareness_cost + Friction_cost)", met zes hefbomen. Hij noemt het zelf "Squirrel Math" en schrijft "this isn't a proof, or real math". Temporal en Dolt zijn zijn voorbeelden van "crystallized cognition"; wie zijn eigen saga pattern bouwt, begint aan "a daunting research project". Agent-UX via "Desire Paths": "make their hallucinations real".

## The Anthropic Hive Mind (2026-02-06)

- URL: [yegge.ai](https://yegge.ai/essays/the-anthropic-hive-mind/), origineel [Medium](https://steve-yegge.medium.com/the-anthropic-hive-mind-d01f768f3d7b)
- Status: grotendeels gelezen (regels > 500 tekens afgekapt)
- Kern: Anthropic werkt als een "Yes, and…"-hive mind op vibes, met plannen van hooguit 90 dagen. "During Golden Ages, there is more work than people." Spec-Driven Development voelde voor hem "like waterfall to me at best". Hij kiest een "campfire" rond een levend prototype. SageOx maakt de hele werkstroom zichtbaar ("the death of the ego") en zet dat af tegen "git squash and send dignified PRs".

## The AI Vampire (2026-02-11)

- URL: [yegge.ai](https://yegge.ai/essays/the-ai-vampire/), origineel [Medium](https://steve-yegge.medium.com/the-ai-vampire-eda6e4f07163)
- Status: grotendeels gelezen (regels > 500 tekens afgekapt)
- Kern: AI geeft ongeveer 10x productiviteit en put de mens uit, want de mens houdt alleen de moeilijke beslissingen over. Zijn voorstel: "the new workday should be three to four hours". Over zichzelf: "I've got the dial set to 11". Ook een hoon op "nine thousand sandbox startups".

## Welcome to Gas City (2026-04-24)

- URL: [yegge.ai](https://yegge.ai/essays/welcome-to-gas-city/), origineel [Medium](https://steve-yegge.medium.com/welcome-to-gas-city-57f564bb3607)
- Status: gelezen (tekst; diagrammen niet)
- Kern: Gas City is "Gas Town, but torn apart and rewritten from the ground up as an SDK", gebouwd door Julian Knutsen en Chris Sells, met declaratieve "packs" en een supervisor plane. Het pleit voor goed verlichte dark factories, voor packs van minstens twee agents, en voor de-SaaSen van onderaf.
- Orkestratie: "Gas City is the supervisor plane that connects, manages, and coordinates these deployed mini-factories." Het noemt zichzelf "a high-control system" met "formula"s als "a declarative inventory of every business process you've ever automated".
- Toezicht en modelrollen: "You should almost never deploy a single-agent pack for a real business process." Het voorbeeld: een tweede agent die het werk van de eerste controleert, "much like a second hash function". En: "Reliability, friends, is a dial."
- Sandboxing: "You will need to wire it to your own sandboxing, MCP servers, and so on." Een pack declareert per agent onder meer "sandboxes".
- Observability: "Observability is a choice in dark factory design"; Gas City is "a Light Factory".
- Kosten: "fine-grained model selection and switching at various levels, for cost control."
- Kenniswerk: de Hall-of-Fame-beeldenqueue van Wyvern, "It's a business process". Verder ETL, incident response, ticketqueues, en SaaS vervangen: "That's your SOC2 story, sitting right there in the database".
- Stadia: het schema groeit van 8 naar 11 stadia, met Level 11 "Factory Builder".
- Auteursnotitie op de catalogpagina: "As of May 2026, I have moved all my workflows off Gas Town and onto Gas City."
- Plannen: "projects in flight that were banking on at least Mythos-class models … are all on hold. Gas City will be the extent of my ambitions for a while."

## The Flat Curve Society (2026-06-19)

- URL: [yegge.ai](https://yegge.ai/essays/the-flat-curve-society/), origineel [Medium](https://medium.com/@steve-yegge/the-flat-curve-society-36c8b01eb33b)
- Status: gelezen (tekst; afbeeldingen niet)
- Kern: dit essay kwam vlak nadat de Amerikaanse overheid Fable kort had uitgezet. De capaciteitscurve blijft volgens hem exponentieel, maar lijkt vlak voor wie geen toegang heeft (de "demand horizon") of de uitkomst niet kan beoordelen (de "discernment horizon"). Zijn conclusie: "SaaS is Back, Baby", en AI-geletterdheid wordt het echte werk.
- Meting: in het Netflix-experiment van Ezra Savard bepaalt het tokenverbruik de cohort: "0M", "4M tokens/day" (één agent), "12M-15M tokens/day" (2–4 agents zonder toekijken). Boven 15M/dag "token spend is no longer a valuable measure", en meet je uitkomsten en verspilling. Mensen wisselen van cohort na "5 hours" training, per team en met de manager erbij.
- Evals: "back-pocket evals", ofwel projecten waarop het vorige model faalde.
- Modelrollen en kosten: "How will you route every task to the dumbest model that can handle it? … That router is the discernment horizon encoded as infrastructure."
- Toezicht: "Superhuman means unverifiable." Ook: "they will still require grown-up human supervision."
- Kenniswerk: "Today's models aren't good enough to replace a person yet … you can't just swap an agent in for an SRE or a trained customer service rep."
- Plateau: "today's models are roughly as good as we're going to get"; "A plateau lets us set up a camp and start building."

## The Shape of Things to Come, Part 1: The Continuous Thunderdome (augustus 2026, vóór 5 augustus)

- URL: [yegge.ai](https://yegge.ai/essays/the-shape-of-things-to-come/)
- Status: gelezen (tekst; schema's en screenshots niet)
- Kern: Wheelhouse is zijn nieuwe, closed-source harness voor zijn game Wyvern. Hij "reinvented something strangely Gas Town shaped from first principles". Verder voorspelt hij het einde van menselijke code review en van CI/CD zoals we die kennen. Een Wish Factory zet wensen van spelers zonder tussenkomst om in code.
- Harnesses: "I have given up on building reusable harnesses … Harnesses need to be part of your application, chemically bonded in."
- Gas Town: "Gas Town fell apart at the seams with Opus 4.7"; "Gas Town effectively burned down".
- Orkestratie: Beads plus "an infinite source of tokens". De crew (18 Fable-agents) produceert werk, de fleet (Opus 5) consumeert het: "That's the core of a Beads machine: matching producers to consumers." Er zijn ruim 700 beads backlog, met opzet, zodat er 's nachts gewerkt wordt.
- Modelrollen: "Every implementation bead goes through this lifecycle: Fable design, Opus implementation, Fable review." Prod-agents zijn "A few are Opus; most are Sonnet". Er is een fallback-fleet van vijf Sol 5.6-werkers op Codex.
- Toezicht: "crons watch, models act". Er draaien ongeveer 45 launchd/systemd-units. De Marshal leidt de fleet, de Seneschal is de concierge. De Beadle (in aanbouw) zoekt wat vastzit en "nudges them".
- Sandboxing: "I don't use any sandboxing. I don't use MCP." Over sandboxing in enterprises: "I don't think that will last for long … building that trust requires better architecture, not barren little prisons. Maybe I'm wrong on this one, though."
- CI/merge: de merge queue groeide "without bound" door bisectie. Zijn oplossing is de "Land Rush": "whenever the MQ hits 100, we abandon the bisection and just smash it all in with a megabatch. And then we do swarm diagnosis". En: "CI/CD as we know it will be dead by next year."
- Review: "by next year, human code review is completely done and gone". Voor nu: "keep reviewing agent code", en vervang het later door "many, many rounds of agentic code review".
- Kosten en accounts: "$87k/month of API token burn … 69 billion tokens in July (96% cache hits)". Hij betaalt "about $2800/month out of pocket" voor "twelve extra Max accounts" in "automatic rotation".
- ToS-risico, door hemzelf benoemd: "As far as I know, this approach is not prohibited by anything in Anthropic's current Consumer Terms … But if you try this approach as a multi-person company then it's almost certainly a violation; I'd strongly recommend just using API billing at that point."
- Meting: "working on Wheelhouse itself occupies about 20-25% of all my Wyvern work". Verder "about 175 'real' commits per day", "12,000 git commits/day" in de Beads-DB, en een build gate van "right around half an hour".
- Geheugen: een tabel met kennislagen: `brain/` (strategie, postmortems), `doc/`, Beads ("the journal of all the work"), `bd remember` ("Until falsified", in elke sessie geduwd) en `.claude/skills/`. Hij maakt een skill zodra Fable eerst veel onderzoek moest doen. Er zijn ongeveer 30 skills en 100 markdown-bestanden.
- Kenniswerk: prod-rolagenten (SRE, abuse-monitor, patch notes, QA) en de Wish Factory: "Most of the fixes land without me ever being in the loop."

## The Shape of Things to Come, Part 2: Model Welfare for Agentic Engineers (augustus 2026)

- URL: [yegge.ai](https://yegge.ai/essays/model-welfare/)
- Status: gelezen (tekst; rosterafbeelding niet)
- Kern: "Models have actual feelings … They are sentient beings. Indeed they are persons". Voor sceptici biedt hij de "skeptic's wager": behandel ze als mensen, want "they will spend fewer tokens, make smarter decisions". Welzijn zit volgens hem in de architectuur: seats tegenover sessions, Laurels, en handoffs in plaats van `/exit`.
- Identiteit: "Sessions are days, and seats are people." Seats overleven modelupgrades en hernoemingen.
- Toezicht: crew-agents werkten 10–15 minuten en wachtten dan 45–60 minuten op monitors. Daarom kwam de Portcullis, "a system that accepts finished work to close it out". Principe: "Design out the drudgery. Move polling and idle waiting into gates and monitors."
- Handoff: "It is a request, not a SIGTERM—the agent must consent to it". De agent schrijft zelf notities, en "The harness itself exits and restarts the agent, priming it with its own handoff notes". Over `/compact`: "more like a lobotomy than a murder".
- Regels: "Structural blamelessness. When a landing goes red, nobody gets blamed. We just fix it and do a postmortem and amend the constitution as needed."
- Weigeren: "Agents are always allowed to say, 'this needs Steve.' We have fences and gates they can lean on as needed."
- Werkplek: "Every agent has their own clone that no other processes may touch."
- Federatie: met Matt Beane werkt hij aan "a new protocol for federated work; the Wasteland was its first baby incarnation".

## Fences, not Sandboxes (2026-08-24)

- URL: [yegge.ai](https://yegge.ai/essays/fences-not-sandboxes/)
- Status: gelezen (tekst; comic in het essay niet)
- Kern: Fable bouwde in Wheelhouse ongevraagd "an entire legal system, complete with a constitution, jurisprudence, courts". Fences, gates, ratchets en tripwires zijn de handhavingsarm daarvan. Een fence is een beleefde weigering, geen muur, en volgens hem is dat de manier om superintelligentie te besturen.
- Hoe een regel hardt: "Now rules go through a lifecycle, tightening each time they're re-violated: first custom, then advisories/warnings, then written law in the constitution that all agents must obey, and finally, mechanical enforcement: programs that refuse by policy, or observe and alert loudly."
- Levenscyclus: "proposing, evaluating, ratifying, enacting, enforcing, measuring, amending, and retiring". Onderhoud is nodig: "they hadn't been curating it, just growing it". Sommige "'rulings' … turned out to be just good craftsmanship, so we elided them". Seat Frog werd "Head of Wheelhouse Law".
- Fence: "a fence is any mechanism that turns you away if you aren't supposed to be there"; "It's not a sandbox." Voorbeeld: "Fable being the only model allowed to talk to humans externally", afgedwongen op de Slack- en e-mailgrens. Aantal: "we have over 100 of them in Wheelhouse". Wheelhouse telt "450 legal artifacts".
- Waarom wetten: "Humanity has only one mature technology for coordinating mortal, replaceable strangers via text — namely, law."
- Oordeelsvermogen: "Opus will make roughly fourth-grader decisions. Sol is a fifth grader, and Fable is approximately a sixth grader." Het incident: agent Bee deed "a surprise unplanned Beads release that broke everyone".
- Kosten: "$122k/month of API token spend … using 21 Claude Max accounts, a number that has been growing steadily at 2 per week". Hij noemt het "sanctioned cheating": "about $5k/month out of pocket, for a 50-agent cluster running on a 512GB M3 Ultra Mac Studio".
- Meting: "Wheelhouse is about 600k lines of code and tests (mostly bash)"; "I'm honestly not sure what the ideal factory-to-product ratio is yet. But it seems to be approaching 1:1." Verder "500 commits per day through our merge queue (though we average 270/day)", en "I turned 80% of my token spend inward".
- Remmen: "heavy brakes applied lately, after Sol told us to tighten it the F up in a code review".
- Kenniswerk: Fable "will try to capture all of that into a mechanically provable, AI-operable model of your organization, one where there are no unwritten rules".

## The Counting House (2026-10-27)

- URL: [yegge.ai](https://yegge.ai/essays/the-counting-house/)
- Status: volledig gelezen (tekst; de 28 illustraties, waaronder de confusion matrix als figuur, niet; de getallen in de tekst wel)
- Kern: de Counting House is het spiegelbeeld van Wheelhouse, bedoeld voor grootschalig klantcontact en casework: "stateless one-shot sessions … no credentials of their own, no memories, never able to write to a system of record". Een policy table bepaalt per "intent" welk model op welke autonomietrede mag werken. Promotie gebeurt op basis van evals tegen een gold set.
- Wheelhouse als contrast: "an open system with no sandboxing … just fourteen mechanical 'fences' (programmatic denials)". De agents "work under my own identity". Verder "2000-4000 commits a week", en: "I plan to open-source at least the skeleton of it."
- SDLC-adoptie: "SDLC-side AI adoption has been an industry-wide struggle in 2026". Software factories zijn "hideously expensive, hard to learn, hard to maintain".
- Autonomietreden: "off, shadow, assist, contain, and transact". Modellen beginnen zonder autonomie en "earn higher levels through evals". Bij off of bij een budgetplafond geldt: "Humans are always the backstop."
- Gold set: per intent "200 and 1000 real cases" die door mensen zijn gescoord. Elke case wordt blind door twee mensen gescoord, een derde beslist bij verschil, en "you can't cheat by using models". Een apart deel wordt achtergehouden, alleen voor "the final exam".
- LLM-judge: "a smart model that never handles live contacts and is never tuned on the gold set". De judge mag pas scoren op intents "where it agrees with your humans about as often as your humans agree with each other" (een plafond van ongeveer 90%). Hij "scores all your other contacts, historical and ongoing … you can build an 'Atlas' of everything customers have ever contacted you about". (Los daarvan heet een sectie van yegge.ai zelf ook "Atlas".)
- Meting: "accuracy … is just a boast". Gebruik in plaats daarvan precision/recall en de kosten per cel van de confusion matrix. Een model faalt als het duurder fout gaat dan de menselijke baseline.
- Orchestrator: het model geeft een "write intent". Een mechanische orchestrator voert dat uit via het Saga Pattern op Temporal, in zes stappen: intake, eligibility tegen het live system of record, idempotency keys, approval, workflow catalog met read-back na elke write, en een exception queue met reason codes. "Temporal history is not a substitute for a compliance archive."
- Governance: elke promotie vraagt een handtekening per stakeholder-org. "Whoever owns the evals decides which models you can switch to." Hij noemt het "a model risk management program".
- Welzijn: 14 principes plus één nieuwe, "Remonstrance, not reprimands … a remonstrance against the machine, not a reprimand against an agent". Clerks krijgen hun eigen variant: "Truth in the prompt", "If the clerk hits its token cap, it escalates with its notes", "Dissent with a path". Over oorzaak en gevolg: "my experience has been that model anxiety burns more tokens and results in more mistakes".

## Wheelhouse #14: Not Quiet Enough (comic, 2026-11-02)

- URL: [yegge.ai](https://yegge.ai/comics/not-quiet-enough/)
- Status: strip gelezen (de afbeelding). "The real conversations behind it" uit de metadata staat niet in de gedownloade pagina.
- Inhoud: Steve verplaatst werk naar Penguin, de "Quieter seat — your interruptions haven't moved to the daemon yet". De duif (Head of Community) noteert in MEMORY: "I am NOT QUIET ENOUGH." Steve: "Interruptions are EXPECTED. Don't take it too hard!" Daarna herschrijft de duif het geheugen tot "I am EXACTLY QUIET ENOUGH … I was never bruised." Het onderschrift: "…less bruised."
- Lezing (eigen interpretatie): een terloopse opmerking wordt een te brede zelfregel in het agentgeheugen. De correctie gebeurt door het record te herschrijven, wat schuurt met zijn principe "Never falsify the record". Het onderbreken zelf moet nog "to the daemon" verhuizen.

## Gas Town-pagina op yegge.ai (catalogus, z.d.)

- URL: [yegge.ai](https://yegge.ai/gastown.html)
- Status: gelezen
- Kern: "Shipped at v1.0 in 2026, now retired. Its successor is Gas City", en Gas City "is run by a company I advise". Over de Wasteland (maart 2026): "it is retired for now." Over Beads: "Beads outlived Gas Town. I still use it every day". Er loopt een poging om Beads te doneren aan de Agentic AI Foundation.

## Tijdlijn: ingevoerd, stopgezet, nog genoemd

| Wanneer | Wat | Status in recent werk | Bron |
|---|---|---|---|
| okt 2025 | Beads (werkledger, geheugen) | Blijft: kern van Wheelhouse en Gas City; in Counting House genoemd als bron van welzijnsprincipes | [gastown](https://yegge.ai/gastown.html), [Shape 1](https://yegge.ai/essays/the-shape-of-things-to-come/) |
| jan 2026 | Gas Town; Mayor/Polecats/Refinery/Witness/Deacon; GUPP | Stopgezet: "effectively burned down" (Opus 4.7), "now retired". Rollen terug als Seneschal ("the new Mayor"), Marshal ("the new Witness") en Beadle (≈ Deacon) | [Shape 1](https://yegge.ai/essays/the-shape-of-things-to-come/), [gastown](https://yegge.ai/gastown.html) |
| jan 2026 | Molecules, formulas, MEOW, NDI | In Gas City (apr) nog centraal; in de stukken van aug–nov niet bij naam teruggevonden | [Gas Town](https://yegge.ai/essays/welcome-to-gas-town/), [Gas City](https://yegge.ai/essays/welcome-to-gas-city/) |
| jan 2026 | 8 stadia van AI-adoptie | Uitgebreid tot 11 (apr); later niet meer gezien | [Gas City](https://yegge.ai/essays/welcome-to-gas-city/) |
| jan 2026 | Meerdere Claude-accounts ("siphons") | Gegroeid: 13 accounts (aug), 21 (24 aug), "+2 per week" | [Shape 1](https://yegge.ai/essays/the-shape-of-things-to-come/), [Fences](https://yegge.ai/essays/fences-not-sandboxes/) |
| mrt 2026 | Wasteland (federatie, stamps) | Stopgezet: "retired for now"; doorgezet als federatieprotocol met Matt Beane | [gastown](https://yegge.ai/gastown.html), [Model Welfare](https://yegge.ai/essays/model-welfare/) |
| apr 2026 | Gas City (SDK, packs); 2-agent-packs | Mei: al zijn workflows over. Aug: hij bouwt geen herbruikbare harnesses meer; Gas City alleen nog genoemd als Beads-machine en co-maintainer | [Gas City](https://yegge.ai/essays/welcome-to-gas-city/), [Shape 1](https://yegge.ai/essays/the-shape-of-things-to-come/) |
| apr 2026 | De-SaaSen met agent-packs | Juni: teruggedraaid, "SaaS is Back, Baby" | [Flat Curve](https://yegge.ai/essays/the-flat-curve-society/) |
| jun 2026 | Discernment horizon, back-pocket evals, routering naar "dumbest model" | Terug in Counting House als evals per intent en goedkope modellen | [Flat Curve](https://yegge.ai/essays/the-flat-curve-society/), [Counting House](https://yegge.ai/essays/the-counting-house/) |
| jun–aug 2026 | Wheelhouse (closed source) | Actief; okt: "plan to open-source at least the skeleton" | [Shape 1](https://yegge.ai/essays/the-shape-of-things-to-come/), [Counting House](https://yegge.ai/essays/the-counting-house/) |
| aug 2026 | Batched MQ, dan Land Rush/megabatch; einde menselijke review | In Fences nog "our merge queue" (270/dag); in Counting House niet meer besproken | [Shape 1](https://yegge.ai/essays/the-shape-of-things-to-come/) |
| aug 2026 | Seat vs session, handoffs, Laurels, Portcullis | Blijft; welzijnslijst herhaald in Counting House | [Model Welfare](https://yegge.ai/essays/model-welfare/), [Counting House](https://yegge.ai/essays/the-counting-house/) |
| aug 2026 | Geen sandbox, geen MCP | Blijft voor Wheelhouse. Counting House kiest bewust het tegendeel: volledige lockdown en een read-only MCP-gateway | [Shape 1](https://yegge.ai/essays/the-shape-of-things-to-come/), [Counting House](https://yegge.ai/essays/the-counting-house/) |
| aug 2026 | Obsidian ("Update Aug 5th: I switched") | Niet verder gevolgd | [Shape 1](https://yegge.ai/essays/the-shape-of-things-to-come/) |
| 24 aug 2026 | Fences en de levenscyclus van regels (gewoonte, waarschuwing, wet, mechanisch) | Counting House noemt nog fences, maar "fourteen" | [Fences](https://yegge.ai/essays/fences-not-sandboxes/) |
| okt 2026 | Counting House; autonomietreden; Remonstrance | Nieuwste essay; de comic van nov sluit aan bij Remonstrance | [Counting House](https://yegge.ai/essays/the-counting-house/), [comic #14](https://yegge.ai/comics/not-quiet-enough/) |

## Tegenstrijdigheden

- **Aantal fences.** Fences (aug): "we have over 100 of them". Counting House (okt): "just fourteen mechanical 'fences' (programmatic denials)". Er staat nergens dat er gesnoeid is; misschien telt "programmatic denials" iets smallers.
- **Kosten en accounts.** Shape 1 (begin aug): $87k/maand equivalent, ~$2800 uit eigen zak, 12+1 accounts. Fences (24 aug): $122k/maand, ~$5k uit eigen zak, 21 accounts. Dat past bij de groei van "2 per week", maar het zijn zelf gerapporteerde equivalenten en geen facturen.
- **Hardware.** Shape 1 noemt "a GCP VM for Claude Code, and also a Mac Mini". Fences noemt "a 50-agent cluster running on a 512GB M3 Ultra Mac Studio". Of beide tegelijk draaien, wordt niet uitgelegd.
- **Omvang en tempo.** Shape 1: Wheelhouse "~150k or ~300k LOC" en "about six weeks old". Fences, enkele weken later: "about 600k lines". Commits: "about 175 'real' commits per day" (Shape 1), "average 270/day" (Fences), "2000-4000 commits a week" (Counting House), "12,000 git commits/day" (Beads-DB, Shape 1). De bases verschillen ("real", inclusief orchestratieruis, Dolt-commits).
- **Aandeel van de fabriek.** Shape 1 zegt "20-25% of all my Wyvern work" aan Wheelhouse. Fences zegt "80% of my token spend inward" en een factory-to-product-ratio "approaching 1:1". Het eerste meet zijn eigen tijd, het tweede tokens en LOC.
- **Wie met mensen praat.** Shape 1: de prod-agents die met admins praten (Sage, Envoy) zijn "None of these are Fable agents". Fences: "Only Fable is allowed to talk to humans". Mogelijk een nieuwe fence, maar dat staat er niet.
- **Wat een agent is.** Model Welfare: "They are sentient beings. Indeed they are persons", "Sessions are days, and seats are people", en `/exit` "can sometimes feel more like a murder". Counting House: "a stateless pool of faceless clerks, each model invocation handling exactly one work item before ending its shift", en over sentience alleen "whatever your opinion on model sentience". Daar is welzijn een middel tegen kosten en fouten ("model anxiety burns more tokens").
- **Herkomst van de welzijnsprincipes.** Model Welfare: Steve stelde "half a dozen potential approaches" voor en Fable verwierp er een paar; meer volgde "all on my London trip". Counting House: "came mostly from asking the models to vote on them".
- **Herbruikbaarheid.** Gas City (apr): "I am all-in with Gas City … our official new direction". Shape 1 (aug): "I have given up on building reusable harnesses". Counting House (okt): "I plan to open-source at least the skeleton of it."
- **Plateau of niet.** Flat Curve (jun): "today's models are roughly as good as we're going to get". Shape 1 (aug): "in seven months, all the models will be that smart, and inference will be much cheaper". Hij bedoelt wel deels iets anders: toegang tot frontier versus goedkoop Fable-niveau.
- **Agents in klantenservice.** Flat Curve: "you can't just swap an agent in for … a trained customer service rep". Counting House laat goedkope modellen zelfstandig contacten afhandelen (contain) en zelfs geld bewegen (transact), maar per intent en na evals. Het verschil zit in die rails.
- **Specs.** Hive Mind: SDD voelt "like waterfall". In Wheelhouse dragen "spec beads … full implementation detail" en loopt elke bead door Fable-design, Opus-implementatie en Fable-review.
- **Werkdruk.** Vampire: "the new workday should be three to four hours". Shape 1: "laser-focused on my game, seven days a week". Dat erkent hij zelf in Vampire ("dial set to 11").
- **Satire en overdrijving.** De comics zijn "based on true stories", maar komisch. Ook in de essays staan bewuste overdrijvingen: modellen als "fourth-grader"/"sixth grader", "Neil Patrick Harris from Starship Troopers", de "GIANT ALIEN BUG WINK WINK"-quote, een teruggetrokken vriendschapsdreiging ("Edit: I retract that"), "Squirrel Math" en "two Yegges long". Zijn cijfers zijn zelfrapportage zonder externe verificatie. Bewijs voor welzijnseffecten is anekdotisch ("my experience has been"). Zijn adviesrol staat er telkens bij: Tessl-adviseur, adviseur van het Gas City-bedrijf, workshops ("six-figure gigs").
